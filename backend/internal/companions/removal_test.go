package companions

import (
	"reflect"
	"strconv"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
)

func (b *book) addName(t *testing.T, name string) core.Record {
	t.Helper()
	res := b.write(t, b.Request(), changes.Command{Name: "createMember", Input: core.Data{"name": name}}, 201)
	return b.record("member", core.Object(res.Body).String("id"))
}

func TestSoleAccountCanRemoveReferencedNameAndUndoAndRedo(t *testing.T) {
	b := newBook()
	name := b.addName(t, "小禾")
	item := b.Seed("item", "", core.Data{"title": "雾川", "participant_ids": []string{name.ID}})
	expense := b.Seed("expense", "", core.Data{
		"amount": core.Data{"currency": "JPY", "amount": 100},
		"payers": []core.Data{{"member_id": name.ID, "amount": 100}},
		"split":  core.Data{"mode": "equal", "parts": []core.Data{{"member_id": b.Actor.MemberID}, {"member_id": name.ID}}},
	})
	cmd := action("requestMemberRemoval", name.ID, 1)
	checkGates(t, b, b.Request(), cmd)
	b.reject(t, b.Request(), action(cmd.Name, name.ID, 2), &core.Error{Code: core.VersionConflict, Current: members.Project(nil, name)})
	removed := b.write(t, b.Request(), cmd, 200)
	check := func(group, status string, version int64) {
		t.Helper()
		record := b.record("member", name.ID)
		want := core.Clone(name.Data)
		want["status"] = status
		ops := b.Image.Groups[group].Ops
		if record.Version != version || record.DeletedAt != nil || !reflect.DeepEqual(record.Data, want) ||
			len(ops) != 1 || ops[0].Action != "update" || !reflect.DeepEqual(ops[0].After, record) ||
			!reflect.DeepEqual(b.record("item", item.ID), item) || !reflect.DeepEqual(b.record("expense", expense.ID), expense) {
			t.Fatalf("expected one status change to %s at version %d with references intact", status, version)
		}
	}
	check(removed.GroupID, "removed", 2)
	if !reflect.DeepEqual(removed.Body, members.Project(nil, b.record("member", name.ID))) {
		t.Fatal("removal response did not include the updated member")
	}
	b.reject(t, b.Request(), cmd, &core.Error{Code: core.NotFound})
	undo := b.write(t, b.Request(), changes.Command{Name: "revertChangeSet", Target: removed.GroupID}, 200)
	check(undo.GroupID, "active", 3)
	redo := b.write(t, b.Request(), changes.Command{Name: "revertChangeSet", Target: undo.GroupID}, 200)
	check(redo.GroupID, "removed", 4)
}

func TestRemovalUndoEnforcesActiveNameAndCapacityAndRedoCannotRemoveClaimedAccount(t *testing.T) {
	b := newBook()
	peer := b.addActor("小禾", 2)
	token := b.enable(t, b.Actor, false)
	name := b.addName(t, "团团")
	remove := func(m core.Record) changes.Result {
		t.Helper()
		return b.write(t, b.Request(), action("requestMemberRemoval", m.ID, m.Version), 200)
	}
	removed := remove(name)
	replacement := b.addName(t, "团团")
	b.cannotUndo(t, removed.GroupID)
	remove(replacement)
	var last core.Record
	for i := range 10 {
		last = b.addName(t, "雾川·"+strconv.Itoa(i+1))
	}
	b.cannotUndo(t, removed.GroupID)
	remove(last)
	undo := b.write(t, b.request(peer), changes.Command{Name: "revertChangeSet", Target: removed.GroupID}, 200)
	if r := b.record("member", name.ID); r.Version != 3 || !reflect.DeepEqual(r.Data, name.Data) {
		t.Fatal("another member could not restore the original name after a slot opened")
	}
	joined := account("星原")
	b.write(t, changes.Request{Actor: joined}, accept(token, name.ID), 200)
	b.cannotUndo(t, undo.GroupID)
	if r := b.record("member", name.ID); r.Data.String("status") != "active" || r.Data["_user_id"] != joined.UserID {
		t.Fatal("redo changed a later binding")
	}
}

// The pre-existing vote predates the direct removal of unclaimed names.
func (b *book) legacyPendingName() core.Record {
	return b.Seed("member", "", core.Data{
		"name": "团团", "status": "active", "order": 3, "color": 2, "_user_id": nil, "avatar_url": nil,
		"pending_removal": core.Data{"requested_by_member_id": b.Actor.MemberID, "requested_at": "2026-12-19T02:00:00Z"},
	})
}

func TestClaimingANameWithdrawsAnyLegacyRemovalVote(t *testing.T) {
	b := newBook()
	peer := b.addActor("小禾", 2)
	name := b.legacyPendingName()
	token := b.enable(t, b.Actor, false)
	claim := b.write(t, changes.Request{Actor: account("团团")}, accept(token, name.ID), 200)
	b.reject(t, b.request(peer), action("approveMemberRemoval", name.ID, 2), core.Rule("no_pending_request"))
	b.cannotUndo(t, claim.GroupID)
	if r := b.record("member", name.ID); r.Data["pending_removal"] != nil || r.Data["_user_id"] == nil || r.Version != 2 {
		t.Fatal("a removal vote targeted the newly bound account")
	}
}

func TestUndoRestoresUnclaimedNameWithoutRevivingLegacyVote(t *testing.T) {
	for _, op := range []string{"requestMemberRemoval", "approveMemberRemoval"} {
		t.Run(op, func(t *testing.T) {
			b := newBook()
			peer := b.addActor("小禾", 2)
			name := b.legacyPendingName()
			res := b.write(t, b.request(peer), action(op, name.ID, 1), 200)
			if d := core.Object(res.Body); d["status"] != "removed" || d["pending_removal"] != nil {
				t.Fatal("a stale vote prevented immediate removal")
			}
			undo := b.write(t, b.Request(), changes.Command{Name: "revertChangeSet", Target: res.GroupID}, 200)
			results, ok := core.Object(undo.Body)["results"].([]core.Data)
			if !ok || len(results) != 2 || results[0]["outcome"] != "skipped" || results[1]["outcome"] != "reverted" {
				t.Fatal("only the status change should have been reversible")
			}
			restored := b.record("member", name.ID)
			if restored.Data["status"] != "active" || restored.Data["pending_removal"] != nil {
				t.Fatal("undo must restore only the name, without reviving an obsolete vote")
			}
			b.reject(t, b.request(peer), action("approveMemberRemoval", name.ID, restored.Version), core.Rule("no_pending_request"))
		})
	}
}

func TestLegacyPlaceholderRemovalOnlyReplaysStatus(t *testing.T) {
	for _, label := range []string{"小\t禾", "小\u200b禾", "小禾\ufe0f"} {
		b := newBook()
		name := b.Seed("member", "", core.Data{
			"name": label, "status": "active", "order": 2, "color": 1, "_user_id": nil, "avatar_url": nil, "pending_removal": nil,
		})
		item := b.Seed("item", "", core.Data{"title": "雾川", "participant_ids": []string{name.ID}})
		expense := b.Seed("expense", "", core.Data{"amount": core.Data{"currency": "JPY", "amount": 100},
			"payers": []core.Data{{"member_id": name.ID, "amount": 100}},
			"split":  core.Data{"mode": "equal", "parts": []core.Data{{"member_id": b.Actor.MemberID}, {"member_id": name.ID}}},
		})
		removed := b.write(t, b.Request(), action("requestMemberRemoval", name.ID, name.Version), 200)
		group := removed.GroupID
		for i, status := range []string{"active", "removed"} {
			change := b.write(t, b.Request(), changes.Command{Name: "revertChangeSet", Target: group}, 200)
			record := b.record("member", name.ID)
			want := core.Clone(name.Data)
			want["status"] = status
			if change.GroupID == "" || record.Version != 3+int64(i) || !reflect.DeepEqual(record.Data, want) ||
				!reflect.DeepEqual(b.record("item", item.ID), item) || !reflect.DeepEqual(b.record("expense", expense.ID), expense) {
				t.Fatalf("expected status %s and unchanged references for legacy %q, got %v", status, label, change.Body)
			}
			group = change.GroupID
		}
	}
}
