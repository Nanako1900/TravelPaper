package members

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func undo(t *testing.T, f *testkit.Fixture, req changes.Request, group string, want string) string {
	t.Helper()
	opID := f.Image.Groups[group].Ops[0].ID
	res, err := f.Engine.Execute(t.Context(), req, changes.Command{Name: "revertChangeSet", Target: group})
	if err != nil {
		t.Fatal(err)
	}
	body := core.Object(res.Body)
	result := core.Data{"op_id": opID, "outcome": want, "reason": nil}
	if want == "skipped" {
		result["reason"] = "changed_since"
		if res.GroupID != "" || body["change_set"] != nil || f.Image.Reversed[opID] != "" || f.Image.Groups[group].Status != "applied" {
			t.Fatal("a skipped undo created a reversal or changed group status")
		}
	} else if !core.ValidID(res.GroupID) || f.Image.Groups[group].Status != "reverted" ||
		core.Object(body["change_set"]).String("id") != res.GroupID || f.Image.Reversed[opID] == "" {
		t.Fatal("undo did not append a reversal group")
	}
	if !reflect.DeepEqual(body["results"], []core.Data{result}) {
		t.Fatalf("undo results = %+v, want %+v", body["results"], result)
	}
	return res.GroupID
}

func TestRenameUndoAndRedoEnforceOwnerAndIncreaseVersion(t *testing.T) {
	f := newBook()
	other := companion(f, core.NewID())
	res, err := f.Engine.Execute(t.Context(), f.Request(), rename(self(f), "团团"))
	if err != nil {
		t.Fatal(err)
	}
	req := f.Request()
	req.Actor.UserID = other.Data.String("_user_id")
	undo(t, f, req, res.GroupID, "skipped")
	if r := self(f); r.Version != 2 || r.Data.String("name") != "团团" {
		t.Fatal("another member reversed the owner's rename")
	}
	inverse := undo(t, f, f.Request(), res.GroupID, "reverted")
	if r := self(f); r.Version != 3 || r.Data.String("name") != "阿树" {
		t.Fatal("undo did not restore the old name with a new version")
	}
	undo(t, f, f.Request(), inverse, "reverted")
	if r := self(f); r.Version != 4 || r.Data.String("name") != "团团" || r.Data.String("_user_id") != f.Actor.UserID {
		t.Fatal("redo changed the binding or used the wrong name or version")
	}
}

func TestUndoSkipsTakenNameAndCanRetryWhenFreed(t *testing.T) {
	f := newBook()
	other := companion(f, nil)
	first, err := f.Engine.Execute(t.Context(), f.Request(), rename(self(f), "团团"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.Engine.Execute(t.Context(), f.Request(), rename(other, "阿树"))
	if err != nil {
		t.Fatal(err)
	}
	undo(t, f, f.Request(), first.GroupID, "skipped")
	if r := self(f); r.Version != 2 || r.Data.String("name") != "团团" {
		t.Fatal("undo reclaimed another member's name")
	}
	undo(t, f, f.Request(), second.GroupID, "reverted")
	undo(t, f, f.Request(), first.GroupID, "reverted")
	if self(f).Data.String("name") != "阿树" || f.Image.Records[other.Key].Data.String("name") != "小禾" {
		t.Fatal("freed names were not restored")
	}
}

func checkGuard(t *testing.T, f *testkit.Fixture, before *core.Record, after core.Record, want *core.Error) {
	t.Helper()
	err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		got := guard(v, before, after)
		if want == nil {
			if got != nil {
				t.Fatalf("guard unexpectedly rejected operation: %v", got)
			}
		} else if e, ok := errors.AsType[*core.Error](got); !ok || !reflect.DeepEqual(e, want) {
			t.Fatalf("guard error = %+v (%v), want %+v", e, got, want)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGuardRejectsBindingApprovalAndNonNameChanges(t *testing.T) {
	f := newBook()
	before := self(f)
	forbid := &core.Error{Code: core.Forbidden}
	for key, value := range (core.Data{
		"_user_id": nil, "status": "removed", "order": 2, "color": 1, "avatar_url": "https://example.org/avatar",
		"pending_removal": core.Data{"requested_by_member_id": core.NewID(), "requested_at": "2026-12-19T02:00:00Z"},
		"name":            strings.Repeat("团", 21),
	}) {
		t.Run(key, func(t *testing.T) {
			after := core.Clone(before)
			after.Data[key] = value
			checkGuard(t, f, &before, after, forbid)
		})
	}
	unclaimed := companion(f, nil)
	claimed := core.Clone(unclaimed)
	claimed.Data["_user_id"] = core.NewID()
	checkGuard(t, f, &unclaimed, claimed, forbid)
	checkGuard(t, f, nil, claimed, forbid)
	deleted := core.Clone(before)
	deleted.DeletedAt = &before.UpdatedAt
	checkGuard(t, f, &before, deleted, forbid)
}

func TestGuardReplaysOnlyUnreferencedUnclaimedNamesOnWeb(t *testing.T) {
	f := newBook()
	member := companion(f, nil)
	delete(f.Image.Records, member.Key)
	checkGuard(t, f, nil, member, nil)
	for key, value := range (core.Data{"order": 1, "color": -1, "pending_removal": core.Data{}, "avatar_url": "https://example.org/avatar"}) {
		proposal := core.Clone(member)
		proposal.Data[key] = value
		checkGuard(t, f, nil, proposal, &core.Error{Code: core.Forbidden})
	}
	tombstone := core.Clone(member)
	tombstone.DeletedAt = &member.UpdatedAt
	f.Image.Records[member.Key] = tombstone
	checkGuard(t, f, &tombstone, member, nil)
	f.Image.Records[member.Key] = member
	checkGuard(t, f, &member, tombstone, nil)
	f.Seed("item", "", core.Data{"title": "雾川", "participant_ids": []string{member.ID}})
	checkGuard(t, f, &member, tombstone, &core.Error{Code: core.Forbidden})
	f.Actor.Via, f.Actor.AIConnectionID = core.MCP, core.NewID()
	f.Actor.Connection = &core.Connection{BookIDs: []string{f.BookID}, Write: true}
	checkGuard(t, f, &member, tombstone, &core.Error{Code: core.HumanOnly})
}

func TestGuardAllowsOnlyTheUnclaimedStatusTransitionOnWeb(t *testing.T) {
	f := newBook()
	active := companion(f, nil)
	removed := core.Clone(active)
	removed.Data["status"] = "removed"
	checkGuard(t, f, &active, removed, nil)
	checkGuard(t, f, &removed, active, nil)
	forbid := &core.Error{Code: core.Forbidden}
	for _, change := range []func(*core.Record){
		func(r *core.Record) { r.Data["name"] = "团团" },
		func(r *core.Record) { r.Data["status"] = "left" },
		func(r *core.Record) { r.Data["order"] = 3 },
		func(r *core.Record) { r.Data["_user_id"] = core.NewID() },
		func(r *core.Record) {
			r.Data["pending_removal"] = core.Data{"requested_by_member_id": f.Actor.MemberID}
		},
		func(r *core.Record) { r.PrivateTo = f.Actor.UserID },
		func(r *core.Record) { r.DeletedAt = &r.UpdatedAt },
	} {
		invalid := core.Clone(active)
		change(&invalid)
		checkGuard(t, f, &removed, invalid, forbid)
		checkGuard(t, f, &invalid, removed, forbid)
	}
	for key, value := range (core.Data{
		"_user_id": core.NewID(), "avatar_url": "https://example.org/avatar", "pending_removal": core.Data{"requested_by_member_id": f.Actor.MemberID},
	}) {
		before, after := core.Clone(active), core.Clone(removed)
		before.Data[key], after.Data[key] = value, value
		checkGuard(t, f, &before, after, forbid)
		checkGuard(t, f, &after, before, forbid)
	}
	f.Actor.Via, f.Actor.AIConnectionID = core.MCP, core.NewID()
	f.Actor.Connection = &core.Connection{BookIDs: []string{f.BookID}, Write: true}
	checkGuard(t, f, &removed, active, &core.Error{Code: core.HumanOnly})
	checkGuard(t, f, &active, removed, &core.Error{Code: core.HumanOnly})
}

func TestGuardCountsOnlyActiveMembersAtTheLimit(t *testing.T) {
	f := newBook()
	member := companion(f, nil)
	tombstone := core.Clone(member)
	tombstone.DeletedAt = &member.UpdatedAt
	f.Image.Records[member.Key] = tombstone
	for i := 1; i <= 11; i++ {
		r := f.Seed("member", "", core.Data{
			"name": strings.Repeat("团", i), "_user_id": nil, "status": "active",
			"order": i + 2, "color": i + 1, "avatar_url": nil, "pending_removal": nil,
		})
		if i == 11 {
			checkGuard(t, f, &tombstone, member, &core.Error{Code: core.RuleViolation, Rule: "member_limit"})
			r.Data["status"] = "left"
			checkGuard(t, f, &tombstone, member, nil)
		}
	}
}
