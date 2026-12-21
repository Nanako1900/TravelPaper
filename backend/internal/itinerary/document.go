package itinerary

import (
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

// These editable item fields are also rendered on reads. The separate
// booking_requested flag belongs to history, not to the public item shape.
var properties = []string{
	"title", "type", "time", "note", "links", "place", "estimate", "estimate_per_person",
	"participant_ids", "highlight", "transport", "stay", "cover_photo_id",
}

var (
	itemKeys   = append(slices.Clone(properties), "date", "sort")
	choiceKeys = append(slices.Clone(itemKeys), "candidates", "chosen_candidate_id", "decide_by")
	patchKeys  = append(slices.Clone(properties), "needs_booking", "candidates", "decide_by")
	createKeys = append(slices.Clone(patchKeys), "date")
)

func document(v *changes.View, old, input core.Data, ids ...string) (core.Data, error) {
	keys := patchKeys
	if old == nil {
		keys = createKeys
	}
	if len(input) == 0 || !fields.Only(input, keys...) {
		return nil, core.Invalid("body")
	}
	if !fields.OptionalBool(input, "needs_booking") {
		return nil, core.Invalid("needs_booking")
	}
	if err := nonemptyObjects(input); err != nil {
		return nil, err
	}
	if old == nil {
		old = core.Data{
			"type": "other", "note": nil, "links": []any{}, "place": nil,
			"estimate": nil, "estimate_per_person": false, "participant_ids": []any{},
			"highlight": false, "transport": nil, "stay": nil, "cover_photo_id": nil,
		}
		if _, supplied := input["time"]; !supplied {
			old["time"] = core.Data{"kind": "none"}
		}
	}
	d := fields.Merge(old, input)
	// Public needs_booking follows the live link. Keep an explicit request
	// for the planner even if that booking is later deleted or reassigned.
	if need, supplied := input["needs_booking"].(bool); need {
		d["booking_requested"] = true
	} else if supplied {
		delete(d, "booking_requested")
	}
	delete(d, "needs_booking")
	if change := core.Object(input["time"]); change != nil {
		switchTimeKind(core.Object(old["time"]), change, core.Object(d["time"]))
	}
	_, assigned := input["participant_ids"]
	if err := validate(v, d, assigned); err != nil {
		return nil, err
	}
	completeDetails(d)
	if err := prepareOptions(v, d, old, input, ids); err != nil {
		return nil, err
	}
	return d, nil
}

func nonemptyObjects(d core.Data) error {
	for _, key := range []string{"time", "place", "estimate", "transport", "stay"} {
		if d[key] != nil && len(core.Object(d[key])) == 0 {
			return core.Invalid(key)
		}
	}
	if fare := core.Object(d["transport"])["fare"]; fare != nil && len(core.Object(fare)) == 0 {
		return core.Invalid("transport.fare")
	}
	return nil
}

func validate(v *changes.View, d core.Data, assigned bool) error {
	if err := checkDate(v, d.String("date")); err != nil {
		return err
	}
	_, highlight := d["highlight"].(bool)
	switch {
	case !fields.Text(d["title"], 80):
		return core.Invalid("title")
	case !slices.Contains([]string{"other", "food", "shop", "sight", "stay", "transport"}, d.String("type")):
		return core.Invalid("type")
	case !highlight:
		return core.Invalid("highlight")
	}
	if err := checkTime(core.Object(d["time"])); err != nil {
		return err
	}
	if err := validateContent(v, d, d); err != nil {
		return err
	}
	return references(v, d, assigned)
}

func checkDate(v *changes.View, date string) error {
	if !fields.Date(date) {
		return core.Invalid("date")
	}
	if !schedule.InBook(v, date) {
		return core.Rule("date_outside_book")
	}
	return nil
}

// Carry the shared start across exact/range changes. Only remove old-only
// properties. An explicitly supplied incompatible property remains invalid.
func switchTimeKind(old, patch, merged core.Data) {
	if old.String("kind") == merged.String("kind") {
		return
	}
	for key := range old {
		if _, supplied := patch[key]; supplied {
			continue
		}
		if key == "start" && (merged.String("kind") == "exact" || merged.String("kind") == "range") {
			continue
		}
		delete(merged, key)
	}
}

func checkTime(d core.Data) error {
	switch d.String("kind") {
	case "none":
		if fields.Only(d, "kind") {
			return nil
		}
	case "period":
		if fields.Only(d, "kind", "label") && fields.Text(d["label"], 10) {
			return nil
		}
	case "exact":
		if fields.Only(d, "kind", "start") && fields.Clock(d.String("start")) {
			return nil
		}
	case "range":
		start, end := d.String("start"), d.String("end")
		if fields.Only(d, "kind", "start", "end") && fields.Clock(start) && fields.Clock(end) {
			if start >= end {
				return core.Rule("invalid_time_range")
			}
			return nil
		}
	}
	return core.Invalid("time")
}

func validEstimate(d core.Data) bool {
	low, lowOK := core.Int64(d["min"])
	high, highOK := core.Int64(d["max"])
	return fields.Only(d, "min", "max", "currency") && fields.Currency(d.String("currency")) &&
		lowOK && highOK && 0 <= low && low <= high && high <= fields.MaxAmount
}

func validPlace(d core.Data) bool {
	return fields.Only(d, "name", "address", "maps_url") && fields.Text(d["name"], 120) &&
		(d["address"] == nil || fields.String(d["address"], 500)) &&
		(d["maps_url"] == nil || fields.URL(d.String("maps_url")))
}

func validLinks(raw any) bool {
	links := fields.Array[core.Data](raw, 20)
	if links == nil {
		return false
	}
	for _, value := range links {
		d := core.Object(value)
		if !fields.Only(d, "label", "url") || !fields.Text(d["label"], 80) || !fields.URL(d.String("url")) {
			return false
		}
	}
	return true
}

func references(v *changes.View, d core.Data, assigned bool) error {
	ids := fields.Array[string](d["participant_ids"], 12)
	if ids == nil {
		return core.Invalid("participant_ids")
	}
	seen := make(map[string]bool)
	for _, val := range ids {
		id, _ := val.(string)
		if !core.ValidID(id) || seen[id] {
			return core.Invalid("participant_ids")
		}
		seen[id] = true
		// An existing assignment is historical when someone leaves. A new
		// assignment requires an active name, with or without an account.
		member, ok := v.Get("member", id)
		if !ok || member.PrivateTo != "" || assigned && member.Data.String("status") != "active" {
			return &core.Error{Code: core.NotFound}
		}
	}
	if d["cover_photo_id"] != nil {
		id := d.String("cover_photo_id")
		if !core.ValidID(id) {
			return core.Invalid("cover_photo_id")
		}
		if !schedule.Photo(v, id) {
			return &core.Error{Code: core.NotFound}
		}
	}
	return nil
}
