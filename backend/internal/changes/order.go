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
	for _, op := range ops {
		if sortMove(op) {
			op.Fields[0]["_reorder"] = ops[0].ID
		}
	}
	// Only pending operations need the original read set. An item left
	// in place can still invalidate the proposed order while it waits.
	ops[0].Day = date
	ops[0].DayVersions = ed.dayVersions(ed.previous, date)
}

func (ed *Editor) dayVersions(img *state.Image, date string) map[string]int64 {
	versions := make(map[string]int64)
	for _, r := range img.Records {
		if r.Kind == "item" && r.DeletedAt == nil && ed.visible(r) && r.Data.String("date") == date {
			versions[r.ID] = r.Version
		}
	}
	return versions
}

func sortMove(op state.Operation) bool {
	return op.Action == "move" && op.After.Kind == "item" && op.Before != nil &&
		op.Before.Key == op.After.Key && op.Before.Data.String("date") == op.After.Data.String("date") &&
		len(op.Fields) == 1 && op.Fields[0].String("name") == "sort"
}

func reorderID(op state.Operation) string {
	if sortMove(op) {
		return op.Fields[0].String("_reorder")
	}
	return ""
}

func (ed *Editor) copyReorder(op state.Operation) {
	if id := reorderID(op); id != "" {
		if last := ed.delta.Ops[len(ed.delta.Ops)-1]; sortMove(last) {
			last.Fields[0]["_reorder"] = id
		}
	}
}

// Give historical guards the final positions of just the selected, live
// sort edits. Checking a half-moved run would falsely reject a retained leg.
// Any stale or ineligible step falls back to normal per-operation checks.
// The actual writes always go through historicalAt, in journal order.
type orderReplay struct {
	id    string
	final *View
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
		p.id, p.final = id, ed.projectOrder(ops[start:end], versions, blocked)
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
