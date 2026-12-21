package members

import (
	"maps"
	"math"
	"reflect"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

// guard allows a rename, the status-only removal of an unclaimed name,
// or the addition/deletion of an unreferenced placeholder. Votes and
// account bindings cannot be changed by replay.
func guard(v *changes.View, before *core.Record, after core.Record) error {
	if after.PrivateTo != "" || before != nil && before.PrivateTo != "" {
		return &core.Error{Code: core.Forbidden}
	}
	d := after.Data
	live := before != nil && before.DeletedAt == nil && after.DeletedAt == nil
	switch {
	case live && before.Data.String("status") != d.String("status"):
		return replayRemoval(v, *before, after)
	case d.String("status") != "active":
		return &core.Error{Code: core.Forbidden}
	case live:
		if err := canRename(v, *before); err != nil {
			return err
		}
		if !onlyChange(before.Data, d, "name") {
			return &core.Error{Code: core.Forbidden}
		}
	default:
		if err := replayPresence(v, before, after); err != nil || after.DeletedAt != nil {
			return err
		}
	}
	if name, err := Name(d["name"]); err != nil || name != d.String("name") {
		return &core.Error{Code: core.Forbidden}
	}
	return checkAvailable(v, d.String("name"), after.ID)
}

func onlyChange(before, after core.Data, key string) bool {
	expected := maps.Clone(before)
	expected[key] = after[key]
	return reflect.DeepEqual(expected, after)
}

func unclaimed(d core.Data) bool {
	return d["_user_id"] == nil && d["pending_removal"] == nil && d["avatar_url"] == nil
}

// A status transition preserves historical references, including legacy
// labels which do not have to pass today's new-name validation.
func replayRemoval(v *changes.View, before, after core.Record) error {
	from, to := before.Data.String("status"), after.Data.String("status")
	switch {
	case v.Actor.Via != core.Web:
		return &core.Error{Code: core.HumanOnly}
	case !unclaimed(before.Data) || !onlyChange(before.Data, after.Data, "status"):
		return &core.Error{Code: core.Forbidden}
	case from == "active" && to == "removed":
		return nil
	case from != "removed" || to != "active":
		return &core.Error{Code: core.Forbidden}
	case len(Ordered(v, true)) >= maxMembers:
		return core.Rule("member_limit")
	}
	return checkAvailable(v, after.Data.String("name"), after.ID)
}

func replayPresence(v *changes.View, before *core.Record, after core.Record) error {
	d := after.Data
	switch {
	case v.Actor.Via != core.Web:
		return &core.Error{Code: core.HumanOnly}
	case !unclaimed(d) || before != nil && !reflect.DeepEqual(before.Data, d):
		return &core.Error{Code: core.Forbidden}
	case after.DeletedAt != nil:
		if before == nil || before.DeletedAt != nil || v.MemberReferenced(after.ID) {
			return &core.Error{Code: core.Forbidden}
		}
		return nil
	case len(Ordered(v, true)) >= maxMembers:
		return core.Rule("member_limit")
	}
	// A restored name keeps its order. A new proposal must still be next.
	order, ok := core.Int64(d["order"])
	if !ok || order < 1 || order > math.MaxInt32 || !fields.Integer(d["color"], 0, math.MaxInt32) ||
		before == nil && order != v.NextMemberOrder() {
		return &core.Error{Code: core.Forbidden}
	}
	return nil
}
