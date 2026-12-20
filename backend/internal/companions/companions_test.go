package companions

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
)

func TestCreateMemberAcceptsOnlyAnAvailableName(t *testing.T) {
	b := newBook()
	cmd := changes.Command{Name: "createMember", Input: core.Data{}}
	b.reject(t, b.Request(), cmd, core.Invalid("name"))
	for _, bad := range []any{nil, false, " ", "小\x00禾", strings.Repeat("团", 21)} {
		cmd.Input["name"] = bad
		b.reject(t, b.Request(), cmd, core.Invalid("name"))
	}
	cmd.Input["name"] = " 小禾 "
	res := b.write(t, b.Request(), cmd, 201)
	id := core.Object(res.Body).String("id")
	g := b.Image.Groups[res.GroupID]
	want := core.Clone(core.Data{
		"id": id, "book_id": b.BookID, "name": "小禾", "version": 1, "status": "active", "color": 1, "order": 2,
		"claimed": false, "avatar_url": nil, "pending_removal": nil, "updated_by_member_id": b.Actor.MemberID,
		"created_at": b.Last.Now, "updated_at": b.Last.Now,
	})
	if !core.ValidID(id) || !reflect.DeepEqual(res.Body, want) || len(g.Ops) != 1 || g.Ops[0].Before != nil ||
		g.Ops[0].Action != "create" || !reflect.DeepEqual(g.Ops[0].After, b.record("member", id)) {
		t.Fatal("new name did not match Member or its creation record")
	}
	b.reject(t, b.Request(), cmd, core.Rule("member_name_taken"))
	cmd.Input["name"] = "阿树"
	b.reject(t, b.Request(), cmd, core.Rule("member_name_taken"))
}

func TestActiveLimitCountsUnclaimedNamesButStillAllowsClaim(t *testing.T) {
	b := newBook()
	token := b.enable(t, b.Actor, false)
	for i := 2; i <= 11; i++ {
		b.Seed("member", "", core.Data{
			"name": "团团·" + strconv.Itoa(i), "order": i, "color": i - 1, "status": "active",
			"_user_id": nil, "pending_removal": nil, "avatar_url": nil,
		})
	}
	former := b.addActor("小禾", 12)
	b.write(t, b.request(former), action("leaveBook", "", 1), 200)
	cmd := changes.Command{Name: "createMember", Input: core.Data{"name": "小禾"}}
	r := b.write(t, b.Request(), cmd, 201)
	id := core.Object(r.Body).String("id")
	if order, _ := core.Int64(core.Object(r.Body)["order"]); order != 13 {
		t.Fatal("order of former member was reused")
	}
	cmd.Input["name"] = "团团"
	b.reject(t, b.Request(), cmd, core.Rule("member_limit"))
	req := changes.Request{Actor: account("团团")}
	b.reject(t, req, accept(token, ""), core.Rule("member_limit"))
	b.write(t, req, accept(token, id), 200)
	if b.record("member", id).Data["_user_id"] != req.Actor.UserID {
		t.Fatal("claim at capacity did not bind the requested name")
	}
}

func TestWebMemberAndVersionGatesForEveryCommand(t *testing.T) {
	b := newBook()
	peer := b.addActor("小禾", 2)
	third := b.addActor("团团", 3)
	token := b.enable(t, b.Actor, false)
	b.write(t, b.Request(), action("requestMemberRemoval", peer.MemberID, 1), 200)
	for _, tc := range []struct {
		req changes.Request
		cmd changes.Command
	}{
		{b.Request(), changes.Command{Name: "createMember", Input: core.Data{"name": "雾川"}}},
		{b.Request(), action("unclaimMember", b.Actor.MemberID, 1)},
		{b.Request(), action("leaveBook", "", 1)},
		{b.Request(), action("requestMemberRemoval", third.MemberID, 1)},
		{b.Request(), action("cancelMemberRemoval", peer.MemberID, 2)},
		{b.request(third), action("approveMemberRemoval", peer.MemberID, 2)},
		{b.Request(), changes.Command{Name: "setInvite", Input: core.Data{"enabled": false}}},
		{changes.Request{Actor: account("星原")}, accept(token, "")},
	} {
		t.Run(tc.cmd.Name, func(t *testing.T) {
			checkGates(t, b, tc.req, tc.cmd)
			if tc.cmd.Version == nil {
				return
			}
			cmd := tc.cmd
			cmd.Version = nil
			b.reject(t, tc.req, cmd, core.Invalid("If-Match"))
			id := cmd.Target
			if cmd.Name == "leaveBook" {
				id = tc.req.Actor.MemberID
			}
			current := members.Project(nil, b.record("member", id))
			stale := int64(9)
			cmd.Version = &stale
			b.reject(t, tc.req, cmd, &core.Error{Code: core.VersionConflict, Current: current})
		})
	}
}

func checkGates(t *testing.T, b *book, req changes.Request, cmd changes.Command) {
	t.Helper()
	unauth := req
	unauth.Actor = core.Actor{Via: core.Web}
	b.reject(t, unauth, cmd, &core.Error{Code: core.Unauthenticated})
	if req.BookID != "" {
		foreign := b.request(testkit.New().Actor)
		foreign.Actor.MemberID = req.Actor.MemberID
		b.reject(t, foreign, cmd, &core.Error{Code: core.NotFound})
	} else {
		b.reject(t, b.request(req.Actor), cmd, &core.Error{Code: core.NotFound})
	}
	mcp := req
	mcp.Actor.Via, mcp.Actor.AIConnectionID = core.MCP, core.NewID()
	mcp.Actor.Connection = &core.Connection{Write: true, BookIDs: []string{b.BookID}}
	b.reject(t, mcp, cmd, &core.Error{Code: core.HumanOnly})
	data := b.record("book", b.BookID).Data
	data["archived"] = true
	b.reject(t, req, cmd, &core.Error{Code: core.BookArchived})
	data["archived"] = false
	cmd.Input = core.Clone(cmd.Input)
	if cmd.Input == nil {
		cmd.Input = core.Data{}
	}
	cmd.Input["_user_id"] = core.NewID()
	b.reject(t, req, cmd, core.Invalid("body"))
}

func TestRemovalExcludesTheTargetAndRequiresTwoClaimedMembers(t *testing.T) {
	b := newBook()
	peer := b.addActor("小禾", 2)
	forbidden := &core.Error{Code: core.Forbidden}
	second := &core.Error{Code: core.NeedsSecondApproval}
	b.reject(t, b.Request(), action("requestMemberRemoval", b.Actor.MemberID, 1), forbidden)
	b.reject(t, b.Request(), action("unclaimMember", peer.MemberID, 1), forbidden)
	b.reject(t, b.Request(), action("requestMemberRemoval", peer.MemberID, 1), second)
	add := b.write(t, b.Request(), changes.Command{Name: "createMember", Input: core.Data{"name": "团团"}}, 201)
	id := core.Object(add.Body).String("id")
	b.reject(t, b.Request(), action("requestMemberRemoval", peer.MemberID, 1), second)
	b.reject(t, b.Request(), action("unclaimMember", id, 1), forbidden)
	b.reject(t, b.Request(), action("cancelMemberRemoval", id, 1), core.Rule("no_pending_request"))
	b.reject(t, b.request(peer), action("approveMemberRemoval", id, 1), core.Rule("no_pending_request"))
	res := b.write(t, b.Request(), action("requestMemberRemoval", id, 1), 200)
	m := core.Object(res.Body)
	want := core.Clone(core.Data{"requested_by_member_id": b.Actor.MemberID, "requested_at": b.Last.Now})
	if m["status"] != "active" || !reflect.DeepEqual(core.Object(m["pending_removal"]), want) {
		t.Fatal("pending name was removed early or request lacked author and timestamp")
	}
	b.cannotUndo(t, res.GroupID)
	b.reject(t, b.request(peer), action("requestMemberRemoval", id, 2), core.Rule("pending_request_exists"))
	b.reject(t, b.Request(), action("approveMemberRemoval", id, 2), second)
	b.reject(t, b.request(peer), action("cancelMemberRemoval", id, 2), forbidden)
	cancel := b.write(t, b.Request(), action("cancelMemberRemoval", id, 2), 204)
	if r := b.record("member", id); cancel.Body != nil || r.Version != 3 || r.Data["pending_removal"] != nil || r.Data["status"] != "active" {
		t.Fatal("cancel did not return 204 and clear the request on the active member")
	}
	b.cannotUndo(t, cancel.GroupID)
	b.write(t, b.Request(), action("requestMemberRemoval", id, 3), 200)
	approved := b.write(t, b.request(peer), action("approveMemberRemoval", id, 4), 200)
	m = core.Object(approved.Body)
	if m["claimed"] != false || m["status"] != "removed" || m["pending_removal"] != nil || m["updated_by_member_id"] != peer.MemberID {
		t.Fatal("unclaimed removal did not preserve the name's binding state or record the other voter")
	}
	b.cannotUndo(t, approved.GroupID)
	b.reject(t, b.Request(), action("requestMemberRemoval", id, 5), &core.Error{Code: core.NotFound})
}

func TestRemovalRequiresAnIndependentCurrentApproverAndCurrentRequester(t *testing.T) {
	b := newBook()
	target := b.addActor("小禾", 2)
	third := b.addActor("团团", 3)
	b.write(t, b.Request(), action("requestMemberRemoval", target.MemberID, 1), 200)
	cmd := action("approveMemberRemoval", target.MemberID, 2)
	for _, a := range []core.Actor{target, b.Actor} {
		b.reject(t, b.request(a), cmd, &core.Error{Code: core.NeedsSecondApproval})
	}
	requester := b.record("member", b.Actor.MemberID)
	requester.Data["status"] = "left"
	b.reject(t, b.request(third), cmd, core.Rule("no_pending_request"))
	requester.Data["status"], requester.Data["_user_id"] = "active", nil
	b.reject(t, b.request(third), cmd, core.Rule("no_pending_request"))
	requester.Data["_user_id"] = b.Actor.UserID
	b.write(t, b.request(third), cmd, 200)
	b.inaccessible(t, target)
}
