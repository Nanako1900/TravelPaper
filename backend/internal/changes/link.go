package changes

import (
	"slices"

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

type relationChange struct {
	before, after any
	source        string
}

// Fold the actual operations, including replays. When an item and booking
// are saved together the existing item operation already advanced its
// version. Reuse it, leaving its normal editable-field diff intact.
func (ed *Editor) refreshLinks() error {
	for _, l := range ed.engine.links {
		touched := map[string]int{}
		links := map[string]relationChange{}
		var ids []string
		change := func(id string, from, to any, source string) {
			if id == "" {
				return
			}
			d, seen := links[id]
			if !seen {
				ids = append(ids, id)
				d.before = from
			}
			d.after, d.source = to, source
			links[id] = d
		}
		for i, op := range ed.delta.Ops {
			switch op.After.Kind {
			case l.target:
				touched[op.After.ID] = i
			case l.source:
				before, after := l.endpoint(op.Before), l.endpoint(&op.After)
				change(before, op.After.ID, nil, op.ID)
				change(after, nil, op.After.ID, op.ID)
			}
		}
		for _, id := range ids {
			d := links[id]
			if d.before == d.after {
				continue
			}
			i, exists := touched[id]
			if !exists {
				r, ok := ed.Get(l.target, id)
				if !ok || r.PrivateTo != "" {
					continue
				}
				i = len(ed.delta.Ops)
				if _, err := ed.Update(r, &r.Version, r.Data); err != nil {
					return err
				}
			}
			op := &ed.delta.Ops[i]
			if op.Action != "update" || slices.ContainsFunc(op.Fields, func(f core.Data) bool { return f.String("name") == l.reverse }) {
				continue
			}
			field := core.Data{"name": l.reverse, "before": d.before, "after": d.after}
			if len(op.Fields) == 0 {
				// This op has no independent edit. Journal projections publish only
				// name/before/after, so the dependency stays inside the transaction log.
				field["_source"] = d.source
			}
			op.Fields = append(op.Fields, field)
			ed.group.Ops[op.Seq-1].Fields = op.Fields
		}
	}
	return nil
}
