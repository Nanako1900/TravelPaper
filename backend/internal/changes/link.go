package changes

import (
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// A unique link has one owner. Its reverse is a projection, never a second
// editable foreign key. A change invalidates stale edits on both ends.
type link struct{ source, field, target, reverse string }

// TrackLink registers a shared, one-to-one projection at startup.
func (e *Engine) TrackLink(source, field, target, reverse string) {
	e.links = append(e.links, link{source, field, target, reverse})
}

func (l link) endpoint(r *core.Record) string {
	if r == nil || r.DeletedAt != nil || r.PrivateTo != "" {
		return ""
	}
	return r.Data.String(l.field)
}

// Process each actual change in order. Two bookings may successively
// own the same item. Collapsing both edges to their net effect would make
// it impossible to undo only the second one.
func (ed *Editor) refreshLinks() error {
	for _, l := range ed.engine.links {
		type edge struct{ source, target string }
		recorded := map[edge]bool{}
		touched := map[string][]int{}
		batch := ed.delta.Ops[ed.linkedThrough:]
		for i, op := range batch {
			if op.After.Kind != l.target {
				continue
			}
			if len(op.Fields) == 1 && op.Fields[0].String("_source") != "" {
				recorded[edge{op.Fields[0].String("_source"), op.After.ID}] = true
				continue
			}
			touched[op.After.ID] = append(touched[op.After.ID], ed.linkedThrough+i)
		}
		change := func(id string, from, to any, source string) error {
			if id == "" || recorded[edge{source, id}] {
				return nil
			}
			// Reuse a version already created by a combined item/booking save.
			var i int
			if existing := touched[id]; len(existing) > 0 {
				i, touched[id] = existing[0], existing[1:]
			} else {
				r, ok := ed.Get(l.target, id)
				if !ok || r.PrivateTo != "" {
					return nil
				}
				i = len(ed.delta.Ops)
				if _, err := ed.Update(r, &r.Version, r.Data); err != nil {
					return err
				}
			}
			op := &ed.delta.Ops[i]
			if op.Action != "update" {
				return nil
			}
			field := core.Data{"name": l.reverse, "before": from, "after": to}
			if len(op.Fields) == 0 {
				// Journal projections publish only name/before/after, so this
				// dependency remains internal to the change log.
				field["_source"] = source
			}
			op.Fields = append(op.Fields, field)
			ed.group.Ops[op.Seq-1].Fields = op.Fields
			return nil
		}
		for _, op := range batch {
			if op.After.Kind != l.source {
				continue
			}
			before, after := l.endpoint(op.Before), l.endpoint(&op.After)
			if before == after {
				continue
			}
			if err := change(before, op.After.ID, nil, op.ID); err != nil {
				return err
			}
			if err := change(after, nil, op.After.ID, op.ID); err != nil {
				return err
			}
		}
	}
	ed.linkedThrough = len(ed.delta.Ops)
	return nil
}
