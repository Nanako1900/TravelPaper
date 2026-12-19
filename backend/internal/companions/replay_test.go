package companions

import (
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestNoopInviteReplayIsBoundToTheOriginalMember(t *testing.T) {
	b := newBook()
	token := b.enable(t, b.Actor, false)
	actor := b.addActor("小禾", 2)
	cmd := accept(token, "")
	req := changes.Request{Actor: actor, IdempotencyKey: "old"}
	first, err := b.Engine.Execute(t.Context(), req, cmd)
	if err != nil || first.GroupID != "" || core.Object(first.Body).String("member_id") != actor.MemberID {
		t.Fatalf("unexpected no-op %v", err)
	}
	b.write(t, b.request(actor), action("leaveBook", "", 1), 200)
	joined := b.write(t, changes.Request{Actor: actor}, cmd, 201)
	if core.Object(joined.Body).String("member_id") == actor.MemberID {
		t.Fatal("reused former member")
	}
	b.reject(t, req, cmd, &core.Error{Code: core.NotFound})
}

func TestClaimAndUnclaimReportOnlyBindingBooleanWhenAvatarAbsent(t *testing.T) {
	b := newBook()
	token := b.enable(t, b.Actor, false)
	peer := account("团团")
	peer.Account.AvatarURL = nil
	m := b.write(t, b.Request(), changes.Command{Name: "createMember", Input: core.Data{"name": "小禾"}}, 201)
	peer.MemberID = core.Object(m.Body).String("id")
	claim := b.write(t, changes.Request{Actor: peer}, accept(token, peer.MemberID), 200)
	release := b.write(t, b.request(peer), action("unclaimMember", peer.MemberID, 2), 200)
	for _, tc := range []struct {
		id      string
		claimed bool
	}{{claim.GroupID, true}, {release.GroupID, false}} {
		group := b.Image.Groups[tc.id]
		if len(group.Ops) != 1 || !reflect.DeepEqual(group.Ops[0].Fields, []core.Data{{"name": "claimed", "before": !tc.claimed, "after": tc.claimed}}) {
			t.Fatal("missing or private membership change")
		}
	}
}

func TestClaimReportsChangedPictureAlongsideBinding(t *testing.T) {
	b := newBook()
	token := b.enable(t, b.Actor, false)
	peer := account("团团")
	m := b.write(t, b.Request(), changes.Command{Name: "createMember", Input: core.Data{"name": "小禾"}}, 201)
	id := core.Object(m.Body).String("id")
	claim := b.write(t, changes.Request{Actor: peer}, accept(token, id), 200)
	want := []core.Data{{"name": "claimed", "before": false, "after": true}, {"name": "avatar_url", "before": nil, "after": *peer.Account.AvatarURL}}
	if !reflect.DeepEqual(b.Image.Groups[claim.GroupID].Ops[0].Fields, want) {
		t.Fatal("unexpected profile fields")
	}
	peer.MemberID = id
	detached := b.write(t, b.request(peer), action("unclaimMember", id, 2), 200)
	for _, field := range want {
		field["before"], field["after"] = field["after"], field["before"]
	}
	if !reflect.DeepEqual(b.Image.Groups[detached.GroupID].Ops[0].Fields, want) {
		t.Fatal("unexpected profile fields on unclaim")
	}
}
