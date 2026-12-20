package itinerary

import (
	"errors"
	"reflect"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

// Replays only apply the requested operation. They cannot silently delete
// a new leg, detach someone else's booking or introduce a dangling link.
func guard(v *changes.View, current *core.Record, next core.Record) error {
	if !core.ValidID(next.ID) || next.BookID != v.BookID || next.PrivateTo != "" ||
		current != nil && (current.BookID != v.BookID || current.PrivateTo != "" || current.Key != next.Key) {
		return &core.Error{Code: core.Forbidden}
	}
	if err := protectOptions(v, current, next); err != nil {
		// Reject partial replays whose selected option no longer matches
		// the projected item, just like any other inconsistent item image.
		if p, ok := errors.AsType[*core.Error](err); ok && p.Code == core.InvalidRequest {
			return &core.Error{Code: core.Forbidden}
		}
		return err
	}
	if next.DeletedAt != nil {
		_, linked := schedule.Linked(v, next.ID)
		if linked || current == nil || current.DeletedAt != nil || !reflect.DeepEqual(current.Data, next.Data) {
			return &core.Error{Code: core.Forbidden}
		}
	} else {
		if err := replayDocument(v, current, next); err != nil {
			return err
		}
	}
	if len(schedule.Displaced(v, next)) != 0 {
		return core.Rule("invalid_leg_endpoints")
	}
	return nil
}

func replayDocument(v *changes.View, current *core.Record, next core.Record) error {
	d := next.Data
	if !fields.String(d["sort"], maxKeyLength) {
		return &core.Error{Code: core.Forbidden}
	}
	if _, restored := d["_restored_from"]; restored {
		if !core.ValidID(d.String("_restored_from")) {
			return &core.Error{Code: core.Forbidden}
		}
		delete(d, "_restored_from") // Guard receives a detached record.
	}
	keys := optionKeysForHistory(d, append(slices.Clone(properties), "date", "sort"))
	if requested, ok := d["booking_requested"]; ok {
		if requested != true {
			return &core.Error{Code: core.Forbidden}
		}
		keys = append(keys, "booking_requested")
	}
	if len(d) != len(keys) || !fields.Only(d, keys...) {
		return &core.Error{Code: core.Forbidden}
	}
	assigned := current == nil || current.DeletedAt != nil || !reflect.DeepEqual(current.Data["participant_ids"], d["participant_ids"])
	if err := validate(v, d, assigned); err != nil {
		if problem, ok := errors.AsType[*core.Error](err); ok && problem.Code == core.InvalidRequest {
			return &core.Error{Code: core.Forbidden}
		}
		return err
	}
	if err := checkPhotos(v, next.ID, d); err != nil {
		return err
	}
	complete := core.Clone(d)
	completeDetails(complete)
	if !reflect.DeepEqual(d, complete) {
		return &core.Error{Code: core.Forbidden}
	}
	count := 0
	for _, r := range schedule.Items(v, d.String("date")) {
		if r.ID != next.ID {
			count++
		}
	}
	if count >= schedule.MaxItems {
		return core.Rule("day_item_limit")
	}
	return nil
}
