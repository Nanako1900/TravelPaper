package companions

import (
	"errors"
	"io/fs"
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestCoverSortsNamesAndNeverIncludesAClaimedMemberID(t *testing.T) {
	first, second := core.NewID(), core.NewID()
	i := changes.Invitation{
		Title: "示例之旅", InvitedBy: "阿树", StartDate: "2026-12-28", EndDate: "2027-01-01",
		Names: []changes.InviteName{
			{Name: "小禾", Order: 3, Color: 2}, {Name: "星原", Order: 4, Color: 3, ID: second},
			{Name: "团团", Order: 2, Color: 1, ID: first}, {Name: "阿树", Order: 1, Color: 0},
		},
	}
	want := core.Data{
		"title": "示例之旅", "invited_by": "阿树", "start_date": "2026-12-28", "end_date": "2027-01-01", "my_book_id": nil,
		"members":   []core.Data{{"name": "阿树", "color": int64(0)}, {"name": "小禾", "color": int64(2)}},
		"unclaimed": []core.Data{{"name": "团团", "color": int64(1), "id": first}, {"name": "星原", "color": int64(3), "id": second}},
	}
	if !reflect.DeepEqual(Cover(i), want) {
		t.Fatal("wrong order, missing required field or unexpected field on cover")
	}
	i.Names = nil
	want["members"], want["unclaimed"] = []core.Data{}, []core.Data{}
	if !reflect.DeepEqual(Cover(i), want) {
		t.Fatal("empty name lists must be arrays")
	}
}

func TestInviteCoverAfterInviterLeavesOmitsFormerMembersAndHidesBookID(t *testing.T) {
	b := newBook()
	peer := b.addActor("小禾", 2)
	b.addActor("雾川", 3)
	former := b.addActor("星原", 4)
	b.record("member", former.MemberID).Data["status"] = "removed"
	token := b.enable(t, peer, false)
	add := b.write(t, b.Request(), changes.Command{Name: "createMember", Input: core.Data{"name": "团团"}}, 201)
	b.write(t, b.request(peer), action("leaveBook", "", 1), 200)
	want := core.Data{
		"title": "示例之旅", "invited_by": "小禾", "start_date": "2026-12-28", "end_date": "2027-01-01",
		"members":   []core.Data{{"name": "阿树", "color": int64(0)}, {"name": "雾川", "color": int64(2)}},
		"unclaimed": []core.Data{{"name": "团团", "color": int64(4), "id": core.Object(add.Body)["id"]}},
	}
	for _, viewer := range []core.Actor{{}, peer, former, account("团团"), b.Actor} {
		want["my_book_id"] = nil
		if viewer.UserID == b.Actor.UserID {
			want["my_book_id"] = b.BookID
		}
		cover, err := b.Engine.InviteCover(t.Context(), Digest(token), viewer)
		if err != nil || !reflect.DeepEqual(Cover(cover), want) {
			t.Fatalf("cover leaked or lost membership data, error %v", err)
		}
	}
}

func TestAcceptInviteClaimsInPlaceAndUnclaimRevokesAccess(t *testing.T) {
	b := newBook()
	token := b.enable(t, b.Actor, false)
	add := b.write(t, b.Request(), changes.Command{Name: "createMember", Input: core.Data{"name": "团团"}}, 201)
	id := core.Object(add.Body).String("id")
	initial := b.record("member", id)
	item := b.Seed("item", "", core.Data{"title": "雾川", "participant_ids": []string{id}})
	b.cannotUndo(t, add.GroupID)
	req := changes.Request{Actor: account("小禾")}
	cmd := accept(token, id)
	res := b.write(t, req, cmd, 200)
	want := core.Data{"book_id": b.BookID, "member_id": id}
	r := b.record("member", id)
	if !reflect.DeepEqual(res.Body, want) || r.Data["name"] != "团团" || r.Data["_user_id"] != req.Actor.UserID ||
		r.Data["avatar_url"] != *req.Actor.Account.AvatarURL || r.Data["order"] != initial.Data["order"] ||
		r.Data["color"] != initial.Data["color"] || r.Version != 2 || !r.CreatedAt.Equal(initial.CreatedAt) || r.By != id {
		t.Fatal("claim changed the existing name, missed the account, or used the wrong writer")
	}
	err := b.Engine.Read(t.Context(), req.Actor, b.BookID, func(v *changes.View) error {
		retained, ok := v.Get("item", item.ID)
		if !ok || v.Actor.MemberID != id || !reflect.DeepEqual(retained, item) {
			t.Fatal("claim lost an existing participant reference")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	b.cannotUndo(t, res.GroupID)
	another := changes.Request{Actor: account("星原")}
	b.reject(t, another, cmd, core.Rule("member_already_claimed"))
	req.Actor.MemberID = id
	released := b.write(t, b.request(req.Actor), action("unclaimMember", id, 2), 200)
	if d := core.Object(released.Body); d["claimed"] != false || d["avatar_url"] != nil || d.String("status") != "active" {
		t.Fatal("unclaim did not clear the profile on the active name")
	}
	b.inaccessible(t, req.Actor)
	b.write(t, another, cmd, 200)
	if r = b.record("member", id); r.Version != 4 || r.Data["_user_id"] != another.Actor.UserID || r.Data["name"] != "团团" {
		t.Fatal("released name was not reclaimable")
	}
}

func TestJoinUsesDisambiguatedProfileWithoutClaimAndReplaysOnce(t *testing.T) {
	b := newBook()
	token := b.enable(t, b.Actor, false)
	add := b.write(t, b.Request(), changes.Command{Name: "createMember", Input: core.Data{"name": "小禾"}}, 201)
	unclaimed := core.Object(add.Body).String("id")
	req := changes.Request{Actor: account("小禾"), IdempotencyKey: "example"}
	cmd := accept(token, "")
	first := b.write(t, req, cmd, 201)
	id := core.Object(first.Body).String("member_id")
	r := b.record("member", id)
	if !core.ValidID(id) || !reflect.DeepEqual(first.Body, core.Data{"book_id": b.BookID, "member_id": id}) ||
		r.Version != 1 || r.Data["name"] != "小禾·2" || r.Data["_user_id"] != req.Actor.UserID ||
		r.Data["avatar_url"] != *req.Actor.Account.AvatarURL || b.record("member", unclaimed).Data["_user_id"] != nil {
		t.Fatal("join used the wrong profile or took another name")
	}
	b.cannotUndo(t, first.GroupID)
	groups := len(b.Image.Groups)
	replay := b.write(t, req, cmd, 201)
	if replay.GroupID != first.GroupID || !reflect.DeepEqual(core.Object(replay.Body), first.Body) {
		t.Fatal("idempotency key did not return the first successful join")
	}
	req.IdempotencyKey = ""
	for _, target := range []string{"", unclaimed, b.Actor.MemberID} {
		again, err := b.Engine.Execute(t.Context(), req, accept(token, target))
		if err != nil || again.Status != 200 || again.GroupID != "" || !reflect.DeepEqual(again.Body, first.Body) ||
			len(b.Image.Groups) != groups || b.record("member", unclaimed).Data["_user_id"] != nil {
			t.Fatal("an existing member's repeat accepted a different name or recorded another operation")
		}
	}
}

func TestAcceptInviteRejectsInvalidNameOrProfileWithoutWriting(t *testing.T) {
	b := newBook()
	token := b.enable(t, b.Actor, false)
	add := b.write(t, b.Request(), changes.Command{Name: "createMember", Input: core.Data{"name": "小禾"}}, 201)
	id := core.Object(add.Body).String("id")
	req := changes.Request{Actor: account("团团")}
	for _, bad := range []any{nil, "", 1, "团团"} {
		cmd := accept(token, id)
		cmd.Input["member_id"] = bad
		b.reject(t, req, cmd, core.Invalid("member_id"))
	}
	b.reject(t, req, accept(token, core.NewID()), &core.Error{Code: core.NotFound})
	former := b.addActor("团团", 3)
	b.write(t, b.request(former), action("leaveBook", "", 1), 200)
	b.reject(t, req, accept(token, former.MemberID), &core.Error{Code: core.NotFound})
	req.Actor.Account.ID = core.NewID()
	before := b.Image
	_, err := b.Engine.Execute(t.Context(), req, accept(token, id))
	if !errors.Is(err, fs.ErrInvalid) || b.Image != before {
		t.Fatalf("profile mismatch did not fail closed, error %v", err)
	}
}
