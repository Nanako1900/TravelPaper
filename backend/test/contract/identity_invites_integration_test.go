//go:build integration

package contract_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func inviteToken(t *testing.T, r reply) string {
	t.Helper()
	wantFields(t, r.body, object{"enabled": true})
	token, ok := strings.CutPrefix(textField(t, r.body, "url"), "http://127.0.0.1:8080/join/")
	if !ok || token == "" || strings.ContainsAny(token, "/?#") {
		t.Fatal("invalid invitation URL")
	}
	return token
}

func openInvite(t *testing.T, s *site, c browser, book string) string {
	t.Helper()
	return inviteToken(t, s.call(t, c, "setInvite", book, `{"enabled":true}`, 200))
}

func rejectOldLink(t *testing.T, s *site, visitor browser, token string) {
	t.Helper()
	wantProblem(t, s.call(t, browser{}, "getInviteCover", token, "", 404), "not_found", nil)
	wantProblem(t, s.call(t, visitor, "acceptInvite", token, "", 404), "not_found", nil)
}

func TestIdentityInviteRotationClosureAndReopening(t *testing.T) {
	s := devSite(t)
	a, b := s.login(t, "阿树"), s.login(t, "小禾")
	book := s.call(t, a, "createBook", "", exampleBook, 201)
	id := textField(t, book.body, "id")
	closed := object{"enabled": false, "url": nil}
	wantFields(t, s.call(t, a, "getInvite", id, "", 200).body, closed)
	first := openInvite(t, s, a, id)
	if openInvite(t, s, a, id) != first || inviteToken(t, s.call(t, a, "getInvite", id, "", 200)) != first {
		t.Fatal("repeated activation or read changed the current link")
	}
	wantInvalid(t, s.call(t, a, "setInvite", id, `{"enabled":false,"rotate":true}`, 400), "rotate")
	wantInvalid(t, s.call(t, a, "setInvite", id, `{"enabled":true}`, 400, "If-Match", `"1"`), "If-Match")
	s.call(t, browser{}, "getInviteCover", first, "", 200)
	second := inviteToken(t, s.call(t, a, "setInvite", id, `{"enabled":true,"rotate":true}`, 200))
	rejectOldLink(t, s, b, first)
	s.call(t, b, "acceptInvite", second, "", 201)
	wantFields(t, s.call(t, b, "setInvite", id, `{"enabled":false}`, 200).body, closed)
	wantFields(t, s.call(t, a, "getInvite", id, "", 200).body, closed)
	rejectOldLink(t, s, b, second)
	third := openInvite(t, s, b, id)
	if third == first || third == second || first == second {
		t.Fatal("link was reused across activations")
	}
	rejectOldLink(t, s, b, first)
	rejectOldLink(t, s, b, second)
	wantFields(t, s.call(t, browser{}, "getInviteCover", third, "", 200).body, object{"invited_by": "小禾"})
	wantFields(t, obj(t, s.call(t, a, "getBook", id, "", 200).body["book"]), object{"version": 1})
	for _, private := range []string{first, second, third, id, a.token, a.csrf, b.token, b.csrf, "示例之旅", "阿树", "小禾"} {
		if strings.Contains(s.logs.String(), private) {
			t.Fatal("private invitation, session or user data in logs")
		}
	}
}

func TestIdentityInviteCoverAndClaimPreserveMemberIdentity(t *testing.T) {
	s := devSite(t)
	a, b := s.login(t, "阿树"), s.login(t, "小禾")
	id := textField(t, s.call(t, a, "createBook", "", exampleBook, 201).body, "id")
	added := s.call(t, a, "createMember", id, `{"name":" 团团 "}`, 201)
	member := textField(t, added.body, "id")
	wantFields(t, added.body, object{"name": "团团", "book_id": id, "claimed": false, "status": "active", "order": 2, "color": 1, "version": 1})
	token := openInvite(t, s, a, id)
	cover := object{
		"title": "示例之旅", "start_date": "2026-12-01", "end_date": "2026-12-05", "invited_by": "阿树", "my_book_id": nil,
		"members":   []any{object{"name": "阿树", "color": float64(0)}},
		"unclaimed": []any{object{"name": "团团", "color": float64(1), "id": member}},
	}
	for _, c := range []browser{{}, b} {
		if !reflect.DeepEqual(s.call(t, c, "getInviteCover", token, "", 200).body, cover) {
			t.Fatal("public cover differs from the allowed fields")
		}
	}
	wantInvalid(t, s.call(t, b, "acceptInvite", token, `{"member_id":null}`, 400), "member_id")
	claim := fmt.Sprintf(`{"member_id":%q}`, member)
	wantInvalid(t, s.call(t, b, "acceptInvite", token, claim, 400, "If-Match", `"1"`), "If-Match")
	joined := s.call(t, b, "acceptInvite", token, claim, 200, "Idempotency-Key", "claim")
	wantFields(t, joined.body, object{"book_id": id, "member_id": member})
	wantReplay(t, joined, s.call(t, b, "acceptInvite", token, claim, 200, "Idempotency-Key", "claim"))
	repeat := s.call(t, b, "acceptInvite", token, "", 200)
	if !reflect.DeepEqual(joined.body, repeat.body) || repeat.header.Get("X-Change-Set") != "" {
		t.Fatal("existing member was not returned without another write")
	}
	cover["members"] = []any{object{"name": "阿树", "color": float64(0)}, object{"name": "团团", "color": float64(1)}}
	cover["unclaimed"], cover["my_book_id"] = []any{}, id
	if !reflect.DeepEqual(s.call(t, b, "getInviteCover", token, "", 200).body, cover) {
		t.Fatal("joined cover did not move the name to the claimed list")
	}
	overview := s.call(t, b, "getBook", id, "", 200)
	wantFields(t, obj(t, overview.body["book"]), object{"me": member})
	wantFields(t, rowsOf(t, overview.body, "members", 2)[1], object{
		"id": member, "claimed": true, "name": "团团", "version": 2, "order": 2, "color": 1,
		"created_at": added.body["created_at"], "updated_by_member_id": member,
	})
}

func TestIdentityUnclaimReleasesNameAndLeaveRetainsHistory(t *testing.T) {
	s := devSite(t)
	a, b, c := s.login(t, "阿树"), s.login(t, "小禾"), s.login(t, "团团")
	id := textField(t, s.call(t, a, "createBook", "", exampleBook, 201).body, "id")
	token := openInvite(t, s, a, id)
	member := textField(t, s.call(t, b, "acceptInvite", token, "", 201).body, "member_id")
	target := id + "/" + member
	wantProblem(t, s.call(t, a, "unclaimMember", target, "", 403, "If-Match", `"1"`), "forbidden", nil)
	unclaimed := s.call(t, b, "unclaimMember", target, "", 200, "If-Match", `"1"`)
	wantFields(t, unclaimed.body, object{"id": member, "claimed": false, "name": "小禾", "status": "active", "version": 2, "avatar_url": nil})
	wantProblem(t, s.call(t, b, "getBook", id, "", 404), "not_found", nil)
	rowsOf(t, s.call(t, b, "listBooks", "", "", 200).body, "items", 0)
	cover := s.call(t, b, "getInviteCover", token, "", 200)
	wantFields(t, cover.body, object{"my_book_id": nil})
	wantFields(t, rowsOf(t, cover.body, "unclaimed", 1)[0], object{"id": member, "name": "小禾"})
	claimed := s.call(t, c, "acceptInvite", token, fmt.Sprintf(`{"member_id":%q}`, member), 200)
	wantFields(t, claimed.body, object{"member_id": member, "book_id": id})
	current := rowsOf(t, s.call(t, a, "listMembers", id, "", 200).body, "items", 2)[1]
	wantFields(t, current, object{"id": member, "claimed": true, "version": 3})
	stale := s.call(t, c, "leaveBook", id, "", 409, "If-Match", `"2"`)
	wantProblem(t, stale, "version_conflict", object{"current": current})
	left := s.call(t, c, "leaveBook", id, "", 200, "If-Match", `"3"`)
	wantFields(t, left.body, object{"id": member, "name": "小禾", "status": "left", "version": 4})
	wantProblem(t, s.call(t, c, "getBook", id, "", 404), "not_found", nil)
	rowsOf(t, s.call(t, a, "getBook", id, "", 200).body, "members", 1)
	wantFields(t, rowsOf(t, s.call(t, a, "listMembers", id, "", 200).body, "items", 2)[1], left.body)
}

func TestIdentityAutoJoinDisambiguatesNamesWithoutClaiming(t *testing.T) {
	s := devSite(t)
	a, b := s.login(t, "阿树"), s.login(t, "小禾")
	body := strings.TrimSuffix(exampleBook, "}") + `,"member_names":["阿树","小禾","小禾·2"]}`
	id := textField(t, s.call(t, a, "createBook", "", body, 201).body, "id")
	token := openInvite(t, s, a, id)
	join := s.call(t, b, "acceptInvite", token, "{}", 201, "Idempotency-Key", "join")
	wantReplay(t, join, s.call(t, b, "acceptInvite", token, "{}", 201, "Idempotency-Key", "join"))
	wantFields(t, join.body, object{"book_id": id})
	list := s.call(t, b, "listMembers", id, "", 200)
	members := rowsOf(t, list.body, "items", 5)
	for i, name := range []string{"阿树·2", "阿树", "小禾", "小禾·2", "小禾·3"} {
		wantFields(t, members[i], object{"name": name, "order": i + 1, "claimed": i == 0 || i == 4, "version": 1})
	}
	wantFields(t, members[4], object{"id": join.body["member_id"]})
	wantRule(t, s.call(t, a, "createMember", id, `{"name":" 小禾 "}`, 422), "member_name_taken")
}

func TestIdentityConcurrentClaimCommitsOnlyOneAccount(t *testing.T) {
	s := devSite(t)
	a, b, c := s.login(t, "阿树"), s.login(t, "小禾"), s.login(t, "团团")
	id := textField(t, s.call(t, a, "createBook", "", exampleBook, 201).body, "id")
	token := openInvite(t, s, a, id)
	member := textField(t, s.call(t, a, "createMember", id, `{"name":"团团"}`, 201).body, "id")
	claim := fmt.Sprintf(`{"member_id":%q}`, member)
	type attempt struct {
		c browser
		w *httptest.ResponseRecorder
	}
	ready, start, results := make(chan struct{}), make(chan struct{}), make(chan attempt, 2)
	for _, actor := range []browser{b, c} {
		req := s.request(t, actor, "acceptInvite", token, claim)
		go func(r *http.Request) {
			w := httptest.NewRecorder()
			ready <- struct{}{}
			<-start
			s.handler.ServeHTTP(w, r)
			results <- attempt{actor, w}
		}(req)
	}
	<-ready
	<-ready
	close(start)
	winner, loser := <-results, <-results
	if loser.w.Code == 200 {
		winner, loser = loser, winner
	}
	joined := s.check(t, "acceptInvite", winner.w, 200)
	wantFields(t, joined.body, object{"book_id": id, "member_id": member})
	if joined.header.Get("X-Change-Set") == "" {
		t.Fatal("claim was not recorded")
	}
	wantRule(t, s.check(t, "acceptInvite", loser.w, 422), "member_already_claimed")
	overview := s.call(t, winner.c, "getBook", id, "", 200)
	wantFields(t, obj(t, overview.body["book"]), object{"me": member})
	wantFields(t, rowsOf(t, overview.body, "members", 2)[1], object{"id": member, "claimed": true, "version": 2})
	wantProblem(t, s.call(t, loser.c, "getBook", id, "", 404), "not_found", nil)
	rowsOf(t, s.call(t, loser.c, "listBooks", "", "", 200).body, "items", 0)
}
