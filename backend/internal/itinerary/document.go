package itinerary

import (
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

// Only these fields belong to the stored business document, in addition to
// date and sort. needs_booking is an instruction affecting a booking row.
var properties = []string{
	"title", "type", "time", "note", "links", "place", "estimate", "estimate_per_person",
	"participant_ids", "highlight", "transport", "stay", "cover_photo_id",
}

func document(v *changes.View, old, input core.Data) (core.Data, error) {
	creating := old == nil
	if len(input) == 0 {
		return nil, core.Invalid("body")
	}
	for key := range input {
		if key != "needs_booking" && (!creating || key != "date") && !slices.Contains(properties, key) {
			return nil, core.Invalid("body")
		}
	}
	if need, present := input["needs_booking"]; present {
		if _, ok := need.(bool); !ok {
			return nil, core.Invalid("needs_booking")
		}
	}
	if err := nonemptyObjects(input); err != nil {
		return nil, err
	}
	if creating {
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
	if need, supplied := input["needs_booking"].(bool); supplied {
		if need {
			d["_booking_requested"] = true
		} else {
			delete(d, "_booking_requested")
		}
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
	if !fields.Text(d["title"], 80) {
		return core.Invalid("title")
	}
	switch d.String("type") {
	case "other", "food", "shop", "sight", "stay", "transport":
	default:
		return core.Invalid("type")
	}
	if d["note"] != nil && !fields.String(d["note"], 2000) {
		return core.Invalid("note")
	}
	for _, key := range []string{"highlight", "estimate_per_person"} {
		if _, ok := d[key].(bool); !ok {
			return core.Invalid(key)
		}
	}
	if err := checkTime(core.Object(d["time"])); err != nil {
		return err
	}
	if !validLinks(d["links"]) {
		return core.Invalid("links")
	}
	if d["estimate"] != nil && !validEstimate(core.Object(d["estimate"])) {
		return core.Invalid("estimate")
	}
	if d["place"] != nil && !validPlace(core.Object(d["place"])) {
		return core.Invalid("place")
	}
	if err := details(v, d); err != nil {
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
	links := array[core.Data](raw, 20)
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

// Support both decoded JSON arrays and the typed slices used by Go callers.
func array[T any](raw any, limit int) []any {
	switch a := raw.(type) {
	case []any:
		if len(a) <= limit {
			return a
		}
	case []T:
		if a != nil && len(a) <= limit {
			out := make([]any, len(a))
			for i := range a {
				out[i] = a[i]
			}
			return out
		}
	}
	return nil
}

func references(v *changes.View, d core.Data, assigned bool) error {
	ids := array[string](d["participant_ids"], 12)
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
