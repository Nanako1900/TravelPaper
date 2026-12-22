package changes

import (
	"maps"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// A reorder can move a whole run of stops without breaking its internal
// legs. Mark the related sort edits in the private journal metadata. This
// survives approval, partial undo and redo without changing public fields.
func (ed *Editor) noteReorder(date string) {
	ops := ed.delta.Ops
	if len(ops) == 0 {
		return
	}
	markOrder(ops)
	// A stationary item or retained leg may change during review too.
	ops[0].Day = date
	ops[0].DayVersions = ed.dayVersions(ed.previous, date)
}

func (ed *Editor) dayVersions(img *state.Image, date string) map[string]int64 {
	versions := make(map[string]int64)
	for _, r := range img.Records {
		if (r.Kind == "item" || r.Kind == "leg") && r.DeletedAt == nil && ed.visible(r) && r.Data.String("date") == date {
			versions[r.Kind+"/"+r.ID] = r.Version
		}
	}
	return versions
}

// A held reorder still requires every committed item and leg version. In
// this approval only, earlier edits may have advanced those versions
// without changing the order, clocks or adjacency the plan relied on.
func (ed *Editor) unchangedOrder(op state.Operation) bool {
	if !maps.Equal(op.DayVersions, ed.dayVersions(ed.previous, op.Day)) {
		return false
	}
	count := 0
	for key, r := range ed.image.Records {
		if (key.Kind != "leg" && key.Kind != "item") || r.DeletedAt != nil || r.Data.String("date") != op.Day || !ed.visible(r) {
			continue
		}
		base, ok := ed.previous.Records[key]
		if !ok || base.DeletedAt != nil || !base.Data.SameFields(r.Data, "date", "sort", "time", "from_item_id", "to_item_id") {
			return false
		}
		count++
	}
	return count == len(op.DayVersions)
}

func orderField(op state.Operation) core.Data {
	if op.Action != "move" || op.After.Kind != "item" || op.Before == nil ||
		op.Before.Key != op.After.Key || op.Before.Data.String("date") != op.After.Data.String("date") {
		return nil
	}
	for _, field := range op.Fields {
		if field.String("name") == "sort" {
			return field
		}
	}
	return nil
}

func markOrder(ops []state.Operation) {
	for _, op := range ops {
		if field := orderField(op); field != nil {
			field["_reorder"] = ops[0].ID
		}
	}
}

func reorderID(op state.Operation) string {
	return orderField(op).String("_reorder")
}

func (ed *Editor) copyReorder(op state.Operation) {
	if id := reorderID(op); id != "" {
		if field := orderField(ed.delta.Ops[len(ed.delta.Ops)-1]); field != nil {
			field["_reorder"] = id
		}
	}
}

// Give historical guards the final positions of just the selected, live
// sort edits. Checking a half-moved run would falsely reject a retained leg.
// Any stale or ineligible step falls back to normal per-operation checks.
// The actual writes always go through historicalAt, in journal order.
type orderReplay struct {
	id      string
	final   *View
	inverse string
}

// Retrying an undo can append another set of inverse operations to the
// same held group. Give each run its own identity for approval and redo.
func (p *orderReplay) markInverse(op state.Operation) {
	if p.inverse == "" {
		p.inverse = op.ID
	}
	if field := orderField(op); field != nil {
		field["_reorder"] = p.inverse
	}
}

// RestoreItemOrder retries moves blocked by one another during a whole
// snapshot restore. Only live items from the same day can enter this pass.
// A missing or ineligible peer leaves the entire run to ordinary skips.
func (ed *Editor) RestoreItemOrder(source, date string, ids []string) (bool, error) {
	if len(ids) < 2 {
		return false, nil
	}
	s, err := ed.Snapshot(source)
	if err != nil {
		return false, err
	}
	run := make([]state.Operation, 0, len(ids))
	for _, id := range ids {
		row, live := ed.Get("item", id)
		old, found := s.View.Get("item", id)
		if !live || !found || row.Data.String("date") != date || old.Data.String("date") != date ||
			old.Data.String("sort") == row.Data.String("sort") {
			return false, nil
		}
		next := row
		next.Data = restoredData(row, old, ed.MissingPrimary(old))
		run = append(run, state.Operation{Action: "move", Before: &row, After: next})
	}
	final := ed.projectOrder(run, nil, nil)
	if final == ed.View {
		return false, nil
	}
	start := len(ed.delta.Ops)
	for _, op := range run {
		if _, err = ed.historicalAt(final, op.Before, op.After, op.Action); err != nil {
			return false, err
		}
	}
	markOrder(ed.delta.Ops[start:])
	return true, nil
}

func (p *orderReplay) view(ed *Editor, ops []state.Operation, i int, versions map[core.Key]int64, blocked map[core.Key]bool) *View {
	id := reorderID(ops[i])
	if id == "" {
		*p = orderReplay{}
		return ed.View
	}
	if id != p.id {
		start, end := i, i+1
		if versions != nil {
			for start > 0 && reorderID(ops[start-1]) == id {
				start--
			}
		} else {
			for end < len(ops) && reorderID(ops[end]) == id {
				end++
			}
		}
		*p = orderReplay{id: id, final: ed.projectOrder(ops[start:end], versions, blocked)}
	}
	return p.final
}

func (ed *Editor) projectOrder(run []state.Operation, versions map[core.Key]int64, blocked map[core.Key]bool) *View {
	guard := ed.engine.guards["item"]
	if len(run) < 2 || guard == nil {
		return ed.View
	}
	v, img := *ed.View, *ed.image
	img.Records = maps.Clone(img.Records)
	v.image = &img
	seen := make(map[core.Key]bool)
	for _, op := range run {
		key := op.After.Key
		current, ok := ed.image.Records[key]
		if !ok || seen[key] || blocked[key] || current.DeletedAt != nil || !ed.visible(current) {
			return ed.View
		}
		seen[key] = true
		if versions == nil && reorderID(op) != "" && !ed.prepareProposal(&op, current, true, nil) {
			return ed.View
		}
		from, to := *op.Before, op.After
		version := current.Version
		if versions != nil {
			from, to = to, from
			if logical, found := versions[key]; found {
				version = logical
			}
		} else if op.Reverses != "" && (ed.originalOf(op) == nil || ed.image.Reversed[op.Reverses] != "") {
			return ed.View
		}
		if version != from.Version || current.Data.String("date") != to.Data.String("date") || !ed.visible(to) || to.DeletedAt != nil {
			return ed.View
		}
		img.Records[key] = to
	}
	// A partial selection or a new leg may make this combination unsafe.
	// Check the entire projection before letting any move rely on a peer.
	for key := range seen {
		row := ed.image.Records[key]
		if err := guard(&v, core.Clone(&row), core.Clone(img.Records[key])); err != nil {
			return ed.View
		}
	}
	return &v
}
