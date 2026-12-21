package itinerary

import (
	"math"
	"reflect"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

// The alternatives belong to their item. A single item revision covers the
// order, the decision and the values projected onto the itinerary.
var optionKeys = []string{"name", "place", "estimate", "estimate_per_person", "links", "note", "stay", "transport"}

var candidateKeys = append(slices.Clone(optionKeys), "id")
var slotKeys = append(slices.Clone(optionKeys), "cover_photo_id")

func candidateList(d core.Data) []any {
	rows, _ := d["candidates"].([]any)
	return rows
}

func candidateAt(d core.Data, id string) int {
	return slices.IndexFunc(candidateList(d), func(raw any) bool { return core.Object(raw).String("id") == id })
}

func reservedOptionID(ids []string, at int) string {
	if at < len(ids) && ids[at] != "" {
		return ids[at]
	}
	return core.NewID()
}

func newCandidates(d, input core.Data, ids []string) error {
	values := fields.Array[core.Data](input["candidates"], math.MaxInt)
	if values == nil {
		return core.Invalid("candidates")
	}
	if len(values) < 2 || len(values) > 6 {
		return core.Rule("candidate_limit")
	}
	rows := make([]any, len(values))
	for i, raw := range values {
		c, err := mergeOption(nil, core.Object(raw))
		if err != nil {
			return err
		}
		c["id"] = reservedOptionID(ids, i)
		rows[i] = c
	}
	d["candidates"], d["chosen_candidate_id"] = rows, nil
	d["decide_by"] = input["decide_by"]
	return nil
}

func mergeOption(old, patch core.Data) (core.Data, error) {
	if len(patch) == 0 || !fields.Only(patch, optionKeys...) {
		return nil, core.Invalid("candidates")
	}
	if err := nonemptyObjects(patch); err != nil {
		return nil, err
	}
	if old == nil {
		old = core.Data{"place": nil, "estimate": nil, "estimate_per_person": false, "links": []any{}, "note": nil, "stay": nil, "transport": nil}
	}
	d := fields.Merge(old, patch)
	completeDetails(d)
	return d, nil
}

// Option names are item titles. Explicitly replacing each field also clears
// absent information when switching from a detailed to a sparse option.
func itemOption(d core.Data) core.Data {
	r := d.Pick(optionKeys[1:]...)
	r["name"] = d["title"]
	return r
}

func applyOption(d, c core.Data) {
	d["title"] = c["name"]
	for _, k := range optionKeys[1:] {
		d[k] = c[k]
	}
}

func prepareOptions(v *changes.View, d, old, input core.Data, ids []string) error {
	if _, ok := input["candidates"]; ok {
		if old["candidates"] != nil {
			return core.Invalid("candidates")
		}
		if err := newCandidates(d, input, ids); err != nil {
			return err
		}
	} else if selected := old.String("chosen_candidate_id"); selected != "" {
		// Normal item edits also edit the selected option. Work on a copy
		// so the unmodified before-image stays available for undo.
		idx := candidateAt(old, selected)
		if idx < 0 {
			return core.Invalid("candidates")
		}
		list := slices.Clone(candidateList(old))
		c := itemOption(d)
		c["id"] = selected
		list[idx] = c
		d["candidates"] = list
	}
	return checkCandidates(v, d)
}

func checkOption(v *changes.View, parent, c core.Data) error {
	if !fields.Text(c["name"], 80) {
		return core.Invalid("name")
	}
	return validateContent(v, parent, c)
}

// A candidate and a regular item use identical content constraints. The
// type and date always come from the parent and cannot be set per option.
func validateContent(v *changes.View, parent, c core.Data) error {
	_, perPerson := c["estimate_per_person"].(bool)
	switch {
	case c["note"] != nil && !fields.String(c["note"], 2000):
		return core.Invalid("note")
	case !perPerson:
		return core.Invalid("estimate_per_person")
	case !validLinks(c["links"]):
		return core.Invalid("links")
	case c["estimate"] != nil && !validEstimate(core.Object(c["estimate"])):
		return core.Invalid("estimate")
	case c["place"] != nil && !validPlace(core.Object(c["place"])):
		return core.Invalid("place")
	}
	return details(v, parent, c)
}

func checkCandidates(v *changes.View, d core.Data) error {
	_, candidates := d["candidates"]
	_, deadline := d["decide_by"]
	rows := candidateList(d)
	switch {
	case !candidates && deadline:
		return core.Invalid("decide_by")
	case !candidates && (d["chosen_candidate_id"] != nil || d["_slot"] != nil):
		return core.Invalid("candidates")
	case !candidates:
		return nil
	case !slices.Contains([]string{"stay", "food", "sight", "transport"}, d.String("type")):
		return core.Rule("candidate_type")
	case d["decide_by"] != nil && !fields.Date(d.String("decide_by")):
		return core.Invalid("decide_by")
	case len(rows) < 2 || len(rows) > 6:
		return core.Rule("candidate_limit")
	}
	seen := map[string]bool{}
	for _, raw := range rows {
		c := core.Object(raw)
		id := c.String("id")
		if !core.ValidID(id) || seen[id] {
			return core.Invalid("candidates")
		}
		seen[id] = true
		if err := checkOption(v, d, c); err != nil {
			return err
		}
		if !fields.Exact(c, candidateKeys...) {
			return core.Invalid("candidates")
		}
	}
	return checkDecision(v, d)
}

func checkDecision(v *changes.View, d core.Data) error {
	if d["chosen_candidate_id"] == nil {
		if d["booking_requested"] == true {
			return core.Rule("item_undecided")
		}
		if _, ok := d["_slot"]; ok {
			return core.Invalid("candidates")
		}
		return nil
	}
	id := d.String("chosen_candidate_id")
	idx := candidateAt(d, id)
	slot := core.Object(d["_slot"])
	if idx < 0 || !fields.Exact(slot, slotKeys...) {
		return core.Invalid("candidates")
	}
	if err := checkOption(v, d, slot); err != nil {
		return err
	}
	match := itemOption(d)
	match["id"] = id
	if !reflect.DeepEqual(match, core.Object(candidateList(d)[idx])) {
		return core.Invalid("chosen_candidate_id")
	}
	return nil
}

func projectOptions(v *changes.View, d core.Data) {
	if d["candidates"] == nil {
		return
	}
	d["undecided"] = core.Undecided(d)
	for _, raw := range candidateList(d) {
		c := core.Object(raw)
		mapLink(c)
		photos := core.Data{"photo_ids": []any{}}
		attachments.Include(v, "candidate", c.String("id"), photos)
		c["photo_ids"] = photos["photo_ids"]
		if c["id"] == d["chosen_candidate_id"] {
			delete(d, "photo_ids")
			if photos["cover_photo_id"] != nil {
				d["photo_ids"] = photos["photo_ids"]
			}
			if d["cover_photo_id"] == nil {
				d["cover_photo_id"] = photos["cover_photo_id"]
			}
		}
	}
}
