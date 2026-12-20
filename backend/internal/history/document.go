package history

import (
	"cmp"
	"reflect"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Only stored business fields participate. In particular a booking's
// expense_id and an item's booking_id are projections of other records.
// Attachments contribute a reference, never a filename, URL or storage key.
var columns = map[string][]string{
	"day": {"city", "photo_id", "title"},
	"item": {"booking_requested", "candidates", "chosen_candidate_id", "cover_photo_id", "date", "decide_by", "estimate", "estimate_per_person", "highlight", "links",
		"note", "participant_ids", "place", "sort", "stay", "time", "title", "transport", "type"},
	"leg":        {"cost", "cost_per_person", "date", "from_item_id", "line", "maps_url", "minutes", "mode", "note", "to_item_id"},
	"booking":    {"assignee_member_id", "confirmation_no", "due_date", "free_cancel_until", "item_id", "note", "paid", "status", "title"},
	"expense":    {"amount", "booking_id", "category", "charged", "date", "description", "item_id", "payers", "split", "tax_refund"},
	"transfer":   {"amount", "from_member_id", "status", "to_member_id"},
	"rate":       {"currency", "rate"},
	"page":       {"body_md", "kind", "pinned_date", "sort", "title"},
	"journal":    {"body_md", "date", "member_id"},
	"attachment": {"role", "target"},
}

var category = map[string]string{
	"day": "items", "item": "items", "leg": "legs", "booking": "bookings",
	"expense": "ledger", "rate": "ledger", "transfer": "ledger",
	"page": "pages", "journal": "pages", "attachment": "attachments",
}

// Cache only accessed, visible documents within this one request. Captures
// made at the same revision share their business content. Different revisions
// always undergo a field comparison, including after an undo.
type image struct {
	view *changes.View
	rows map[core.Key]*core.Record
}

func document(v *changes.View) image {
	keys := v.LiveKeys()
	d := image{view: v, rows: make(map[core.Key]*core.Record, len(keys))}
	for _, key := range keys {
		if columns[key.Kind] != nil {
			d.rows[key] = nil
		}
	}
	return d
}

func (d image) record(key core.Key) core.Record {
	row, live := d.rows[key]
	if !live {
		return core.Record{}
	}
	if row == nil {
		r, _ := d.view.Get(key.Kind, key.ID)
		projected := project(d.view, r)
		row = &projected
		d.rows[key] = row
	}
	return *row
}

func project(v *changes.View, r core.Record) core.Record {
	if r.Kind == "attachment" {
		r.Data = fileReference(v, r)
		return r
	}
	data := core.Data{}
	for _, name := range columns[r.Kind] {
		if value := r.Data[name]; value != nil {
			data[name] = value
		}
	}
	r.Data = core.Object(core.PublicValue(data))
	return r
}

type difference struct {
	key           core.Key
	before, after core.Record
	fileSection   string
}

func (d difference) kind() string {
	switch {
	case d.before.ID == "":
		return "add"
	case d.after.ID == "":
		return "remove"
	default:
		return "modify"
	}
}

func (d difference) fields() []core.Data {
	out := []core.Data{}
	for _, name := range columns[d.key.Kind] {
		before, after := d.before.Data[name], d.after.Data[name]
		if !reflect.DeepEqual(before, after) {
			out = append(out, core.Data{"name": name, "before": before, "after": after})
		}
	}
	return out
}

func (d difference) content() core.Record {
	if d.after.ID != "" {
		return d.after
	}
	return d.before
}

func (d difference) section() string {
	switch d.key.Kind {
	case "day":
		return d.key.ID
	case "item", "leg":
		return d.content().Data.String("date")
	case "attachment":
		return d.fileSection
	default:
		return category[d.key.Kind]
	}
}

// Cleared day metadata retains its version for optimistic locking, but
// represents the same empty calendar day as a day that was never edited.
func (d difference) changed() bool {
	if d.key.Kind == "day" && len(d.before.Data) == 0 && len(d.after.Data) == 0 {
		return false
	}
	return !reflect.DeepEqual(d.before.Data, d.after.Data)
}

func differences(now *changes.View, before, after image) []difference {
	out := []difference{}
	add := func(key core.Key) {
		_, had := before.rows[key]
		_, has := after.rows[key]
		if had && has && before.view.Revision(key) == after.view.Revision(key) {
			return
		}
		if !readable(now, key) || !readable(before.view, key) || !readable(after.view, key) {
			return
		}
		d := difference{key: key, before: before.record(key), after: after.record(key)}
		if d.changed() {
			if key.Kind == "attachment" {
				d.fileSection = d.attachmentSection(before, after)
			}
			out = append(out, d)
		}
	}
	for key := range before.rows {
		add(key)
	}
	for key := range after.rows {
		if _, found := before.rows[key]; !found {
			add(key)
		}
	}
	slices.SortFunc(out, func(a, b difference) int {
		return cmp.Or(cmp.Compare(a.section(), b.section()), cmp.Compare(a.key.Kind, b.key.Kind),
			cmp.Compare(a.content().Data.String("sort"), b.content().Data.String("sort")), cmp.Compare(a.key.ID, b.key.ID))
	})
	return out
}

// A snapshot can outlive its trash entry. Revision preserves the deletion's
// attribution while the public version for a missing record remains zero.
func (d difference) source(now *changes.View, to changes.Snapshot) changes.Source {
	rev := to.View.Revision(d.key)
	if rev == 0 && to.View != now {
		switch {
		case !to.CreatedAt.After(d.before.CreatedAt):
			// Going back before creation, including its automatic before-image.
			rev = d.before.Version
		case to.Kind == "final":
			// A final can copy an earlier snapshot. Its publication time
			// alone does not prove which deletion, if any, it captured.
			return changes.Source{}
		default:
			return now.DeletionBefore(d.key, to.CreatedAt)
		}
	}
	src, _ := now.Origin(d.key, rev)
	return src
}

func address(k core.Key) core.Data {
	out := core.Data{"entity": k.Kind, "entity_id": k.ID, "date": nil}
	if k.Kind == "day" {
		out["date"], out["entity_id"] = k.ID, nil
	}
	return out
}
