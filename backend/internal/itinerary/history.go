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
	if !v.SharedChange(current, next) {
		return &core.Error{Code: core.Forbidden}
	}
	if err := protectOptions(v, current, next); err != nil {
		return replayError(err)
	}
	if next.DeletedAt != nil {
		if _, linked := schedule.Linked(v, next.ID); linked || changes.CheckDeletion(current, next) != nil {
			return &core.Error{Code: core.Forbidden}
		}
	} else if err := replayDocument(v, current, next); err != nil {
		return err
	}
	if len(schedule.Displaced(v, next)) != 0 {
		return core.Rule("invalid_leg_endpoints")
	}
	return nil
}

// A malformed stored document cannot be accepted as a new user edit.
func replayError(err error) error {
	if p, ok := errors.AsType[*core.Error](err); ok && p.Code == core.InvalidRequest {
		return &core.Error{Code: core.Forbidden}
	}
	return err
}

func replayDocument(v *changes.View, current *core.Record, next core.Record) error {
	d := next.Data
	if !fields.String(d["sort"], maxKeyLength) || !changes.StripRestore(d) {
		return &core.Error{Code: core.Forbidden}
	}
	keys := slices.Clip(itemKeys)
	if _, ok := d["candidates"]; ok {
		keys = slices.Clip(choiceKeys)
		if d["chosen_candidate_id"] != nil {
			keys = append(keys, "_slot")
		}
	}
	if requested, ok := d["booking_requested"]; ok {
		if requested != true {
			return &core.Error{Code: core.Forbidden}
		}
		keys = append(keys, "booking_requested")
	}
	if !fields.Exact(d, keys...) {
		return &core.Error{Code: core.Forbidden}
	}
	assigned := current == nil || current.DeletedAt != nil || !reflect.DeepEqual(current.Data["participant_ids"], d["participant_ids"])
	if err := validate(v, d, assigned); err != nil {
		return replayError(err)
	}
	if err := checkPhotos(v, next.ID, d); err != nil {
		return err
	}
	// Replay receives a detached copy. A missing nullable property still
	// means the stored image was incomplete.
	if completeDetails(d) {
		return &core.Error{Code: core.Forbidden}
	}
	peers := schedule.Items(v, d.String("date"))
	peers = slices.DeleteFunc(peers, func(r core.Record) bool { return r.ID == next.ID })
	if len(peers) >= schedule.MaxItems {
		return core.Rule("day_item_limit")
	}
	return nil
}
