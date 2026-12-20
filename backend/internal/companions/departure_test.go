package companions

import (
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
)

func TestDepartureWithdrawsOnlyThatMembersRequestsInTheSameGroup(t *testing.T) {
	for _, tc := range []struct {
		command, status string
	}{
		{"unclaimMember", "active"}, {"leaveBook", "left"}, {"approveMemberRemoval", "removed"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			b := newBook()
			peer, third := b.addActor("小禾", 2), b.addActor("团团", 3)
			other := b.addActor("雾川", 4)
			b.record("book", b.BookID).Data["pending_deletion"] = core.Data{
				"requested_by_member_id": peer.MemberID, "requested_at": "2026-12-19T02:00:00Z",
			}
			b.write(t, b.request(peer), action("requestMemberRemoval", b.Actor.MemberID, 1), 200)
			b.write(t, b.request(peer), action("requestMemberRemoval", third.MemberID, 1), 200)
			b.write(t, b.Request(), action("requestMemberRemoval", other.MemberID, 1), 200)
			b.write(t, b.Request(), action("requestMemberRemoval", peer.MemberID, 1), 200)
			unrelated := b.record("member", other.MemberID)
			cmd, req := action(tc.command, peer.MemberID, 2), b.request(peer)
			switch tc.command {
			case "leaveBook":
				cmd.Target = ""
			case "approveMemberRemoval":
				req = b.request(third)
			}
			res := b.write(t, req, cmd, 200)
			assertDeparture(t, b, res, peer, tc.status)
			for _, a := range []core.Actor{b.Actor, third} {
				m := b.record("member", a.MemberID)
				if m.Version != 3 || m.Data["pending_removal"] != nil || m.Data["status"] != "active" {
					t.Fatal("departed member's pending vote survived on a peer")
				}
				b.reject(t, b.Request(), action("approveMemberRemoval", a.MemberID, 3), core.Rule("no_pending_request"))
			}
			if !reflect.DeepEqual(unrelated, b.record("member", other.MemberID)) {
				t.Fatal("another member's request was withdrawn")
			}
			b.inaccessible(t, peer)
			b.cannotUndo(t, res.GroupID)
		})
	}
}

func assertDeparture(t *testing.T, b *book, res changes.Result, a core.Actor, status string) {
	t.Helper()
	if len(b.Image.Groups[res.GroupID].Ops) != 4 {
		t.Fatal("the departure and three withdrawals must be applied in one group")
	}
	if r := b.record("book", b.BookID); r.Version != 2 || r.Data["pending_deletion"] != nil {
		t.Fatal("departed member's pending deletion survived")
	}
	m := b.record("member", a.MemberID)
	if m.Version != 3 || m.Data["name"] != "小禾" || m.Data["status"] != status || m.Data["pending_removal"] != nil ||
		!reflect.DeepEqual(res.Body, members.Project(nil, m)) {
		t.Fatal("departure did not return and retain the updated historical name")
	}
	if status == "active" {
		if m.Data["_user_id"] != nil || m.Data["avatar_url"] != nil {
			t.Fatal("unclaim retained account information")
		}
	} else if m.Data["_user_id"] != a.UserID || m.Data["avatar_url"] != *a.Account.AvatarURL {
		t.Fatal("former member lost their historical binding")
	}
}

func TestLeavingKeepsAnotherMembersBookDeletionPending(t *testing.T) {
	b := newBook()
	peer := b.addActor("小禾", 2)
	b.record("book", b.BookID).Data["pending_deletion"] = map[string]any{
		"requested_by_member_id": b.Actor.MemberID, "requested_at": "2026-12-19T02:00:00Z",
	}
	before := b.record("book", b.BookID)
	res := b.write(t, b.request(peer), action("leaveBook", "", 1), 200)
	if !reflect.DeepEqual(before, b.record("book", b.BookID)) || len(b.Image.Groups[res.GroupID].Ops) != 1 {
		t.Fatal("leaving affected a deletion requested by another account")
	}
	b.reject(t, b.Request(), action("requestMemberRemoval", peer.MemberID, 2), &core.Error{Code: core.NotFound})
}

func TestRemovingClaimedMemberAlsoClosesKnownLinkAtApproval(t *testing.T) {
	b := newBook()
	target := b.addActor("小禾", 2)
	third := b.addActor("团团", 3)
	token := b.enable(t, target, false)
	res := b.write(t, b.Request(), action("requestMemberRemoval", target.MemberID, 1), 200)
	if _, err := b.Engine.InviteCover(t.Context(), Digest(token), target); err != nil {
		t.Fatalf("request closed link without approval: %v", err)
	}
	req := b.request(third)
	b.reject(t, req, action("approveMemberRemoval", target.MemberID, 1), &core.Error{Code: core.VersionConflict, Current: res.Body})
	approved := b.write(t, req, action("approveMemberRemoval", target.MemberID, 2), 200)
	group := b.Image.Groups[approved.GroupID]
	if len(group.Ops) != 2 || b.record("book", b.BookID).Version != 1 ||
		!reflect.DeepEqual(b.record("invite", b.BookID).Data, core.Data{"enabled": false}) {
		t.Fatal("approval must remove the member and close the link together without editing the book")
	}
	if err := b.invite(t, third, core.Data{"enabled": false, "url": nil}); err != nil {
		t.Fatal(err)
	}
	b.cannotUndo(t, approved.GroupID)
	b.invalidLink(t, token)
	b.reject(t, changes.Request{Actor: target}, accept(token, ""), &core.Error{Code: core.NotFound})
	b.enable(t, third, false)
	b.invalidLink(t, token)
}

func TestRemovingAnUnclaimedNameKeepsTheCurrentInvitation(t *testing.T) {
	b := newBook()
	peer := b.addActor("小禾", 2)
	token := b.enable(t, b.Actor, false)
	invite := b.record("invite", b.BookID)
	id := b.addName(t, "团团").ID
	res := b.write(t, b.request(peer), action("requestMemberRemoval", id, 1), 200)
	if core.Object(res.Body).String("status") != "removed" || len(b.Image.Groups[res.GroupID].Ops) != 1 ||
		!reflect.DeepEqual(invite, b.record("invite", b.BookID)) {
		t.Fatal("removing an unclaimed name changed the active invitation")
	}
	b.reject(t, b.Request(), action("approveMemberRemoval", id, 2), &core.Error{Code: core.NotFound})
	b.reject(t, changes.Request{Actor: account("团团")}, accept(token, id), &core.Error{Code: core.NotFound})
	b.write(t, changes.Request{Actor: account("团团")}, accept(token, ""), 201)
}

func TestLastClaimedDepartureDeletesTheBookInTheSameGroup(t *testing.T) {
	b := newBook()
	peer := b.addActor("小禾", 2)
	b.write(t, b.request(peer), action("leaveBook", "", 1), 200)
	token := b.enable(t, b.Actor, false)
	name := b.addName(t, "团团")
	req := b.Request()
	req.IdempotencyKey = "last-departure"
	cmd := action("leaveBook", "", 1)
	b.reject(t, req, action("leaveBook", "", 2), &core.Error{Code: core.VersionConflict, Current: members.Project(nil, b.record("member", b.Actor.MemberID))})
	res := b.write(t, req, cmd, 200)
	book := b.record("book", b.BookID)
	ops := b.Image.Groups[res.GroupID].Ops
	if len(ops) != 2 || ops[0].After.ID != b.Actor.MemberID || ops[0].After.Data["status"] != "left" ||
		ops[1].Action != "delete" || !reflect.DeepEqual(ops[1].After, book) ||
		book.DeletedAt == nil || !book.DeletedAt.Equal(b.Last.Now) || book.Data["_recover_member_id"] != b.Actor.MemberID ||
		book.Data["pending_deletion"] != nil || !reflect.DeepEqual(name, b.record("member", name.ID)) ||
		!reflect.DeepEqual(res.Body, members.Project(nil, ops[0].After)) {
		t.Fatal("last departure must retain names and atomically delete the book for the last account")
	}
	b.inaccessible(t, b.Actor)
	b.invalidLink(t, token)
	again := b.write(t, req, cmd, 200)
	if again.GroupID != res.GroupID || core.Object(again.Body).String("status") != "left" {
		t.Fatal("last departure retry lost its original result")
	}
	b.reject(t, b.request(peer), cmd, &core.Error{Code: core.NotFound})
}

func TestUnclaimingTheLastAccountStillAllowsReclaimByInvite(t *testing.T) {
	b := newBook()
	token := b.enable(t, b.Actor, false)
	b.write(t, b.Request(), action("unclaimMember", b.Actor.MemberID, 1), 200)
	if b.record("book", b.BookID).DeletedAt != nil {
		t.Fatal("unclaiming a name must not delete the book")
	}
	b.inaccessible(t, b.Actor)
	b.write(t, changes.Request{Actor: account("小禾")}, accept(token, b.Actor.MemberID), 200)
}
