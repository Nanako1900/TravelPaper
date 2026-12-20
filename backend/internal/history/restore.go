package history

import (
	"errors"
	"reflect"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

type restoration struct {
	ed         *changes.Editor
	source     string
	operations int
	changed    map[core.Key]bool
	photos     []core.Key
	skipped    []core.Data
	settled    bool
	relink     bool
}

func newRestoration(ed *changes.Editor, source string, ledger bool) (*restoration, error) {
	r := &restoration{ed: ed, source: source, skipped: []core.Data{}, changed: map[core.Key]bool{}}
	if ledger {
		var err error
		r.settled, err = ed.Settled()
		if err != nil {
			return nil, err
		}
	}
	return r, nil
}

// A selected cover can take multiple writes. Each one makes progress for
// dependency retries, but snapshot results count each entity only once.
func (r *restoration) count(key core.Key) {
	r.changed[key] = true
	r.operations++
}

func (r *restoration) skip(key core.Key, reason string) {
	item := address(key)
	item["reason"] = reason
	r.skipped = append(r.skipped, item)
}

func (r *restoration) result() changes.Result {
	restored := r.operations
	if r.source != "" {
		restored = len(r.changed)
	}
	body := core.Data{"change_set_id": nil, "restored": restored, "skipped": r.skipped}
	if restored > 0 {
		body["change_set_id"] = r.ed.GroupID()
	}
	return changes.Result{Body: body}
}

func restoreDifference(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	if c.Target != "" {
		return changes.Result{}, core.Invalid("body")
	}
	if _, group := c.Input["change_set_id"]; group {
		if len(c.Input) != 1 || !core.ValidID(c.Input.String("change_set_id")) {
			return changes.Result{}, core.Invalid("change_set_id")
		}
		if c.Version != nil {
			return changes.Result{}, core.Invalid("If-Match")
		}
		return restoreGroup(ed, c.Input.String("change_set_id"))
	}
	key, err := parseKey(c.Input)
	if err != nil {
		return changes.Result{}, err
	}
	if c.Version == nil || *c.Version < 0 || *c.Version > 999999999999999 {
		return changes.Result{}, core.Invalid("If-Match")
	}
	from, err := ed.Snapshot(c.Input.String("from"))
	if err != nil {
		return changes.Result{}, err
	}
	if !readable(ed.View, key) || !readable(from.View, key) {
		return changes.Result{}, &core.Error{Code: core.NotFound}
	}
	before, had := from.View.Get(key.Kind, key.ID)
	current, has := ed.Get(key.Kind, key.ID)
	if !had && !has && ed.Revision(key) == 0 && from.View.Revision(key) == 0 {
		return changes.Result{}, &core.Error{Code: core.NotFound}
	}
	d := difference{key: key, before: project(from.View, before), after: project(ed.View, current)}
	if *c.Version != current.Version {
		return changes.Result{}, conflict(d)
	}
	return restoreOne(ed, d, from, c.Input.String("field"))
}

func parseKey(body core.Data) (core.Key, error) {
	if !core.ValidID(body.String("from")) {
		return core.Key{}, core.Invalid("from")
	}
	kind := body.String("entity")
	if columns[kind] == nil {
		return core.Key{}, core.Invalid("entity")
	}
	field, supplied := body["field"]
	if supplied && (!slices.Contains(columns[kind], body.String("field")) || kind == "attachment" && field != "role") {
		return core.Key{}, core.Invalid("field")
	}
	if kind == "day" {
		if !fields.Only(body, "from", "entity", "date", "field") || !fields.Date(body.String("date")) {
			return core.Key{}, core.Invalid("date")
		}
		return core.Key{Kind: kind, ID: body.String("date")}, nil
	}
	if !fields.Only(body, "from", "entity", "entity_id", "field") || !core.ValidID(body.String("entity_id")) {
		return core.Key{}, core.Invalid("entity_id")
	}
	return core.Key{Kind: kind, ID: body.String("entity_id")}, nil
}

func conflict(d difference) error {
	current := address(d.key)
	current["version"], current["updated_by_member_id"] = d.after.Version, nullable(d.after.By)
	d.before = core.Record{}
	current["fields"] = d.fields()
	return &core.Error{Code: core.VersionConflict, Current: current}
}

func restoreOne(ed *changes.Editor, d difference, from changes.Snapshot, field string) (changes.Result, error) {
	// The legacy role selector always restores the whole filing, including
	// a move between two targets with the same role, or a removed file.
	if d.key.Kind == "attachment" {
		field = ""
	}
	if field != "" && (d.after.ID == "" || d.before.ID == "" && d.key.Kind != "day") {
		return changes.Result{}, core.Invalid("field")
	}
	if !d.changed() || field != "" && reflect.DeepEqual(d.before.Data[field], d.after.Data[field]) {
		return (&restoration{skipped: []core.Data{}}).result(), nil
	}
	r, err := newRestoration(ed, from.ID, d.sharedLedger())
	if err != nil {
		return changes.Result{}, err
	}
	// A single field must not transplant a quote into a different
	// settlement unit. Whole-record guards compare the hidden unit too.
	changedUnit := d.key.Kind == "rate" && field == "rate" &&
		from.View.Book().Data.String("settle_currency") != ed.Book().Data.String("settle_currency")
	if changedUnit || d.splitsDecision(field) {
		r.skip(d.key, "conflict")
		return r.result(), nil
	}
	reason, err := r.apply(d, field)
	if err != nil {
		return changes.Result{}, err
	}
	if reason != "" {
		r.skip(d.key, reason)
	}
	return r.result(), nil
}

// A decision, its selected option and the values shown on the item must
// move together. In particular, restoring a selected title into a public
// placeholder would expose a choice the group has not made.
func (d difference) splitsDecision(field string) bool {
	if d.key.Kind != "item" || field == "" {
		return false
	}
	old, now := d.before.Data, d.after.Data
	selected := now.String("chosen_candidate_id")
	switch field {
	case "chosen_candidate_id":
		return true
	case "decide_by", "candidates":
		if old["candidates"] == nil || now["candidates"] == nil {
			return true
		}
		if field == "candidates" && selected != "" {
			return !reflect.DeepEqual(option(old, selected), option(now, selected))
		}
	case "title", "place", "estimate", "estimate_per_person", "links", "note", "stay", "transport":
		return selected != "" || old["chosen_candidate_id"] != nil
	}
	return false
}

func option(item core.Data, id string) core.Data {
	rows, _ := item["candidates"].([]any)
	for _, raw := range rows {
		if row := core.Object(raw); row.String("id") == id {
			return row
		}
	}
	return nil
}

func (r *restoration) apply(d difference, field string) (string, error) {
	if reason := r.protected(d); reason != "" {
		return reason, nil
	}
	ok, err := r.ed.RestoreRecord(r.source, d.key, field)
	if err != nil {
		return skipReason(err)
	}
	if ok {
		r.count(d.key)
	}
	return "", nil
}

func (r *restoration) protected(d difference) string {
	if r.settled && d.sharedLedger() {
		return "settled"
	}
	switch d.key.Kind {
	case "transfer":
		if d.before.Data.String("status") == "confirmed" || d.after.Data.String("status") == "confirmed" {
			return "settled"
		}
	case "journal":
		if d.content().Data.String("member_id") != r.ed.Actor.MemberID {
			return "forbidden"
		}
	case "attachment":
		if !r.ed.CanRestoreFiles() {
			return "forbidden"
		}
	case "item":
		if d.before.ID == "" {
			if _, linked := schedule.Linked(r.ed.View, d.key.ID); linked {
				return "referenced"
			}
		}
	}
	return ""
}

// Only domain-level refusal is a partial restore. A failed transaction or
// exceeding the operation bound must roll the entire request back.
func skipReason(err error) (string, error) {
	problem, ok := errors.AsType[*core.Error](err)
	if !ok {
		return "", err
	}
	switch problem.Code {
	case core.Forbidden, core.HumanOnly:
		return "forbidden", nil
	case core.NotFound:
		return "referenced", nil
	case core.VersionConflict:
		return "conflict", nil
	case core.RuleViolation:
		switch problem.Rule {
		case "change_set_not_appendable":
			return "", err
		case "already_exists", "invalid_leg_endpoints", "item_undecided":
			return "referenced", nil
		default:
			return "conflict", nil
		}
	}
	return "", err
}
