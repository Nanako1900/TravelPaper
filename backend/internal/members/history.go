package members

import (
	"maps"
	"math"
	"reflect"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// guard applies today's permissions to historical images. A rename must leave
// the binding, approvals and every other field exactly as they are now.
func guard(v *changes.View, before *core.Record, after core.Record) error {
	if after.PrivateTo != "" || before != nil && before.PrivateTo != "" {
		return &core.Error{Code: core.Forbidden}
	}
	liveUpdate := before != nil && before.DeletedAt == nil && after.DeletedAt == nil
	switch {
	case liveUpdate && before.Data.String("status") != after.Data.String("status"):
		return guardRemoval(v, *before, after)
	case after.Data.String("status") != "active":
		return &core.Error{Code: core.Forbidden}
	case !liveUpdate:
		if err := guardPresence(v, before, after); err != nil || after.DeletedAt != nil {
			return err
		}
	default:
		if err := canRename(v, *before); err != nil {
			return err
		}
		renamed := maps.Clone(before.Data)
		renamed["name"] = after.Data["name"]
		if !reflect.DeepEqual(renamed, after.Data) {
			return &core.Error{Code: core.Forbidden}
		}
	}
	name, err := Name(after.Data["name"])
	if err != nil || name != after.Data.String("name") {
		return &core.Error{Code: core.Forbidden}
	}
	if !Available(v, name, after.ID) {
		return core.Rule("member_name_taken")
	}
	return nil
}

// Replaying removal keeps the member row and every historical reference.
// Neither direction may bind an account, change a vote or revive a leaver.
func guardRemoval(v *changes.View, before, after core.Record) error {
	if v.Actor.Via != core.Web {
		return &core.Error{Code: core.HumanOnly}
	}
	from, to := before.Data.String("status"), after.Data.String("status")
	remove := from == "active" && to == "removed"
	restore := from == "removed" && to == "active"
	if !remove && !restore ||
		before.Data["_user_id"] != nil || before.Data["pending_removal"] != nil || before.Data["avatar_url"] != nil {
		return &core.Error{Code: core.Forbidden}
	}
	want := maps.Clone(before.Data)
	want["status"] = to
	if !reflect.DeepEqual(want, after.Data) {
		return &core.Error{Code: core.Forbidden}
	}
	if restore {
		// Only status changed. Recheck current constraints without treating
		// an existing legacy label as a new name or a rename.
		if len(Ordered(v, true)) >= maxMembers {
			return core.Rule("member_limit")
		}
		if !Available(v, after.Data.String("name"), after.ID) {
			return core.Rule("member_name_taken")
		}
	}
	return nil
}

// Undoing an addition can actually hide the member row. References must
// continue to block that operation even though they allow a status change.
func guardPresence(v *changes.View, before *core.Record, after core.Record) error {
	if v.Actor.Via != core.Web {
		return &core.Error{Code: core.HumanOnly}
	}
	d := after.Data
	if d["_user_id"] != nil || d["pending_removal"] != nil || d["avatar_url"] != nil ||
		before != nil && !reflect.DeepEqual(before.Data, d) {
		return &core.Error{Code: core.Forbidden}
	}
	if after.DeletedAt != nil {
		if before == nil || before.DeletedAt != nil || v.MemberReferenced(after.ID) {
			return &core.Error{Code: core.Forbidden}
		}
		return nil
	}
	if len(Ordered(v, true)) >= maxMembers {
		return core.Rule("member_limit")
	}
	// A fresh proposal may have lost its reserved position to another
	// addition. A restored tombstone keeps its original order.
	order, okOrder := core.Int64(d["order"])
	color, okColor := core.Int64(d["color"])
	if !okOrder || order < 1 || order > math.MaxInt32 || !okColor || color < 0 || color > math.MaxInt32 ||
		before == nil && order != v.NextMemberOrder() {
		return &core.Error{Code: core.Forbidden}
	}
	return nil
}
