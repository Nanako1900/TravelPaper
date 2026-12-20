package changes

import (
	"maps"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// ForExport applies the illustration policy before computing reverse links,
// snapshot differences, journal pages and trash. It narrows the authorized
// view for the duration of the same read transaction. The original view and
// the stored history remain available to the book's members.
func (v *View) ForExport() *View {
	hidden := bookOnlyIDs(v.image)
	if len(hidden) == 0 {
		return v
	}
	out, img := *v, *v.image
	out.image = &img
	img.Records = hidden.records(img.Records)
	img.Snapshots = maps.Clone(img.Snapshots)
	for id, s := range img.Snapshots {
		copyOfSnapshot := *s
		copyOfSnapshot.Records = hidden.records(s.Records)
		img.Snapshots[id] = &copyOfSnapshot
	}
	img.Groups = maps.Clone(img.Groups)
	for id, g := range img.Groups {
		img.Groups[id] = hidden.group(g, img.Reversed)
	}
	return &out
}

type hiddenPhotos map[string]bool

// A deleted file can be absent from the live image yet still occur in a
// snapshot or journal entry. Proposed uploads may never have had a live row.
func bookOnlyIDs(img *state.Image) hiddenPhotos {
	ids := hiddenPhotos{}
	type file struct{ object, digest string }
	blocked := map[string]bool{}
	own := map[string]file{}
	add := func(r core.Record, applied bool) {
		if r.Kind != "attachment" || r.Data.String("role") != "photo" {
			return
		}
		f := file{r.Data.String("_object"), r.Data.String("_digest")}
		if core.BookOnlyPhoto(r) {
			ids[r.ID] = true
			// A proposal must not reclassify an existing photo.
			if applied && r.PrivateTo == "" {
				blocked[f.object], blocked[f.digest] = true, true
			}
		} else {
			own[r.ID] = f
		}
	}
	for _, r := range img.Records {
		add(r, true)
	}
	for _, s := range img.Snapshots {
		for _, r := range s.Records {
			add(r, true)
		}
	}
	for _, g := range img.Groups {
		for i, ops := range [][]state.Operation{g.Ops, g.Pending} {
			applied := i == 0
			for _, op := range ops {
				add(op.After, applied)
				if op.Before != nil {
					add(*op.Before, applied)
				}
			}
		}
	}
	delete(blocked, "")
	for id, f := range own {
		if blocked[f.object] || blocked[f.digest] {
			ids[id] = true
		}
	}
	return ids
}

// Only copy a snapshot's index when one of its rows needs redaction.
// Attachment lists (including those of candidates) are computed at read time.
func (ids hiddenPhotos) records(rows map[core.Key]core.Record) map[core.Key]core.Record {
	var out map[core.Key]core.Record
	for k, r := range rows {
		remove := k.Kind == "attachment" && ids[k.ID]
		field := primaryField(k.Kind)
		if !remove && !ids[r.Data.String(field)] {
			continue
		}
		if out == nil {
			out = maps.Clone(rows)
		}
		if remove {
			delete(out, k)
			continue
		}
		r.Data = maps.Clone(r.Data)
		r.Data[field] = nil
		out[k] = r
	}
	if out == nil {
		return rows
	}
	return out
}

// Redact only the affected side of a primary photo selection. If the edit
// also changed the title or switched from an own photo, keep that change.
func (ids hiddenPhotos) fields(fields []core.Data) ([]core.Data, bool) {
	for i, field := range fields {
		switch field.String("name") {
		case "photo_id", "cover_photo_id":
		default:
			continue
		}
		before, after := ids[field.String("before")], ids[field.String("after")]
		if !before && !after {
			continue
		}
		out := slices.Clone(fields)
		f := maps.Clone(field)
		if before {
			f["before"] = nil
		}
		if after {
			f["after"] = nil
		}
		if f["before"] == nil && f["after"] == nil {
			return slices.Delete(out, i, i+1), true
		}
		out[i] = f
		return out, true
	}
	return fields, false
}

func (ids hiddenPhotos) group(g *state.Group, reversed map[string]string) *state.Group {
	pending := g.Status == "held" || g.Status == "discarded"
	src := g.Ops
	if pending {
		src = g.Pending
	}
	var out []state.Operation
	for i, op := range src {
		remove := op.After.Kind == "attachment" && ids[op.After.ID]
		fields, changed := ids.fields(op.Fields)
		if remove || changed {
			if out == nil {
				out = make([]state.Operation, i, len(src))
				copy(out, src[:i])
			}
			if remove || len(fields) == 0 {
				continue
			}
			op.Fields = fields
		}
		if out != nil {
			out = append(out, op)
		}
	}
	if out == nil {
		return g
	}
	result := *g
	// The AI summary may name an operation the export omits.
	result.Summary = nil
	if pending {
		result.Pending = out
		return &result
	}
	result.Ops = out
	if g.Status == "partially_reverted" {
		n := 0
		for _, op := range out {
			if reversed[op.ID] != "" {
				n++
			}
		}
		switch {
		case n == 0:
			result.Status = "applied"
		case n == len(out):
			result.Status = "reverted"
		}
	}
	return &result
}
