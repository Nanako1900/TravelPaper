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
	if after.PrivateTo != "" || before != nil && before.PrivateTo != "" || after.Data.String("status") != "active" {
		return &core.Error{Code: core.Forbidden}
	}
	if before == nil || before.DeletedAt != nil || after.DeletedAt != nil {
		if err := guardPresence(v, before, after); err != nil || after.DeletedAt != nil {
			return err
		}
	} else {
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

// Only adding an unclaimed name may be undone or redone. Removing a person
// or changing account access requires the dedicated identity workflow.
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
	active := 0
	for _, r := range v.List("member") {
		if r.Data.String("status") == "active" {
			active++
		}
	}
	if active >= 12 {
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
