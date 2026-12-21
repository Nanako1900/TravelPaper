//go:build integration

package contract_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

const (
	openShare  = `{"enabled":true}`
	closeShare = `{"enabled":false}`
)

func saveShare(t *testing.T, s *site, user browser, book string, version int, patch string, headers ...string) reply {
	t.Helper()
	headers = append(headers, "If-Match", fmt.Sprintf(`"%d"`, version))
	saved := s.call(t, user, "setShare", book, patch, 200, headers...)
	wantFields(t, saved.body, object{"version": version + 1})
	if !core.ValidID(saved.header.Get("X-Change-Set")) || saved.header.Get("Cache-Control") != "no-store" {
		t.Fatal("missing change set or cache protection on share edit")
	}
	read := s.call(t, user, "getShare", book, "", 200)
	if !reflect.DeepEqual(read.body, saved.body) || read.header.Get("Cache-Control") != "no-store" {
		t.Fatal("share readback changed or allowed caching")
	}
	return saved
}

func TestB5ShareOnlyWebMembersCanReadOrWrite(t *testing.T) {
	v := visit(t)
	outsider := v.login(t, "团团")
	other := v.call(t, outsider, "createBook", "", exampleBook, 201)
	v.call(t, outsider, "getShare", textField(t, other.body, "id"), "", 200)
	opened := saveShare(t, v.site, v.owner, v.book, 0, openShare)
	token := textField(t, opened.body, "token")
	wantFields(t, opened.body, object{"url": v.local.URL + "/s/" + token, "updated_by_member_id": v.member})
	wantFields(t, obj(t, v.tool(t, "get_book", object{"book_id": v.book}, "")["book"]), object{"me": v.member})
	for _, q := range []identityRequest{
		{"getShare", v.book, "", ""}, {"setShare", v.book, closeShare, `"1"`},
	} {
		q.checkAccess(t, v.site, v.owner, outsider)
		headers := v.bearer()
		if q.version != "" {
			headers = append(headers, "If-Match", q.version)
		}
		for _, user := range []browser{{}, v.owner} {
			wantProblem(t, v.call(t, user, q.op, v.book, q.body, 403, headers...), "human_only", nil)
		}
	}
	for _, name := range []string{"get_share", "set_share", "revoke_share"} {
		v.tool(t, name, object{"book_id": v.book}, "human_only")
	}
	wantProblem(t, v.call(t, outsider, "setShare", v.book, closeShare, 404, "If-Match", `"0"`), "not_found", nil)
	wrong := browser{token: v.owner.token, csrf: v.peer.csrf}
	wantProblem(t, v.call(t, wrong, "setShare", v.book, closeShare, 403, "If-Match", `"1"`), "forbidden", nil)
	wantFields(t, v.call(t, v.peer, "getShare", v.book, "", 200).body, opened.body)
	archived := v.call(t, v.owner, "archiveBook", v.book, "", 200, "If-Match", `"1"`)
	wantFields(t, archived.body, object{"archived": true})
	peer := obj(t, v.call(t, v.peer, "getBook", v.book, "", 200).body["book"])
	closed := saveShare(t, v.site, v.peer, v.book, 1, closeShare)
	wantFields(t, closed.body, object{"enabled": false, "token": nil, "url": nil, "updated_by_member_id": peer["me"]})
	reader := anonymousShare(t, v.site)
	reader.user, reader.headers = v.owner, v.bearer()
	reader.rejected(t, token, core.NewID())
	v.cleanLogs(t)
	shareLogs(t, v.site, token, v.book, v.member, outsider.token, outsider.csrf)
}

func TestB5ShareSimultaneousFirstSavesSeeOneCommittedLink(t *testing.T) {
	s, a, book, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, book)
	type attempt struct {
		member   string
		response *httptest.ResponseRecorder
	}
	start, done := make(chan struct{}), make(chan attempt, 2)
	for user, member := range map[browser]string{a: me, b: peer} {
		req := s.request(t, user, "setShare", book, openShare, "If-Match", `"0"`)
		go func() {
			<-start
			w := httptest.NewRecorder()
			s.handler.ServeHTTP(w, req)
			done <- attempt{member, w}
		}()
	}
	close(start)
	winner, other := <-done, <-done
	if other.response.Code == 200 {
		winner, other = other, winner
	}
	saved := s.check(t, "setShare", winner.response, 200)
	wantFields(t, saved.body, object{"version": 1, "updated_by_member_id": winner.member, "enabled": true})
	conflict := s.check(t, "setShare", other.response, 409)
	wantProblem(t, conflict, "version_conflict", object{"current": saved.body})
	wantFields(t, s.call(t, a, "getShare", book, "", 200).body, saved.body)
	history := itineraryChange(t, s, b, book, saved)
	wantFields(t, history, object{"op_count": 1, "status": "applied"})
	wantFields(t, obj(t, history["actor"]), object{"member_id": winner.member, "via": "web"})
	anonymousShare(t, s).read(t, newShareToken(t, saved), "", 200)
}

func TestB5ShareValidationAndConflictDoNotEditSettings(t *testing.T) {
	s, a, book, me := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, book)
	initial := s.call(t, a, "getShare", book, "", 200)
	off := object{"stay_names": false, "ledger": false, "tax_refunds": false, "journals": false}
	wantFields(t, initial.body, object{"enabled": false, "mode": "live", "include": off, "expires_at": nil, "expires_on": nil,
		"version": 0, "updated_at": nil, "updated_by_member_id": nil, "token": nil, "url": nil})
	for _, headers := range [][]string{nil, {"If-Match", "0"}, {"If-Match", `"0"`, "If-Match", `"0"`}} {
		wantInvalid(t, s.call(t, a, "setShare", book, openShare, 400, headers...), "If-Match")
	}
	wantProblem(t, s.call(t, a, "setShare", book, openShare, 409, "If-Match", `"1"`), "version_conflict", object{"current": initial.body})
	const enable = `{"enabled":true,"mode":"live","rotate":false,"include":{"journals":false},"expires_on":null}`
	for _, tc := range []struct{ from, to, field string }{
		{"true", "null", "enabled"}, {`"live"`, `"draft"`, "mode"},
		{`"rotate":false`, `"rotate":1`, "rotate"}, {`"journals":false`, `"journals":true`, "include"},
		{"journals", "external_photos", "include"}, {"journals", "attachments", "include"}, {`"journals":false`, `"ledger":null`, "include"},
		{"null", `"2026-02-29"`, "expires_on"}, {"expires_on", "token", "body"},
	} {
		bad := strings.Replace(enable, tc.from, tc.to, 1)
		wantInvalid(t, s.call(t, a, "setShare", book, bad, 400, "If-Match", `"0"`), tc.field)
	}
	wantRule(t, s.call(t, a, "setShare", book, strings.Replace(enable, "live", "final", 1), 422, "If-Match", `"0"`), "no_final")
	wantFields(t, s.call(t, b, "getShare", book, "", 200).body, initial.body)
	saved := saveShare(t, s, a, book, 0, enable)
	wantFields(t, saved.body, object{"enabled": true, "mode": "live", "include": off, "updated_by_member_id": me})
	wantProblem(t, s.call(t, b, "setShare", book, closeShare, 409, "If-Match", `"0"`), "version_conflict", object{"current": saved.body})
	wantFields(t, s.call(t, b, "getShare", book, "", 200).body, saved.body)
	saveShare(t, s, b, book, 1, closeShare)
}

func TestB5ShareActivityOnlyReportsSwitchAndUndoCannotReopen(t *testing.T) {
	s, a, book, me := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, book)
	opened := saveShare(t, s, a, book, 0, openShare)
	group := opened.header.Get("X-Change-Set")
	const patch = `{"rotate":true,"include":{"ledger":true}}`
	wantProblem(t, s.call(t, b, "setShare", book, patch, 403, "If-Match", `"1"`, "X-Change-Set", group), "forbidden", nil)
	changed := saveShare(t, s, a, book, 1, patch, "X-Change-Set", group)
	if changed.header.Get("X-Change-Set") != group || changed.body["token"] == opened.body["token"] {
		t.Fatal("same-author append did not rotate in the supplied group")
	}
	history := itineraryChange(t, s, b, book, changed)
	wantFields(t, history, object{"status": "applied", "op_count": 2})
	wantFields(t, obj(t, history["actor"]), object{"via": "web", "member_id": me})
	ops := rowsOf(t, history, "ops", 2)
	for i, before := range []any{nil, true} {
		wantFields(t, ops[i], object{"entity": "book", "entity_id": book, "action": "update", "title": nil,
			"fields": []any{object{"name": "share_enabled", "before": before, "after": true}}})
	}
	closed := saveShare(t, s, b, book, 2, closeShare)
	op := rowsOf(t, itineraryChange(t, s, a, book, closed), "ops", 1)[0]
	wantFields(t, op, object{"fields": []any{object{"name": "share_enabled", "before": true, "after": false}}})
	undo := s.call(t, a, "revertChangeSet", book+"/"+closed.header.Get("X-Change-Set"), "", 200)
	wantFields(t, rowsOf(t, undo.body, "results", 1)[0], object{"op_id": op["id"], "outcome": "skipped", "reason": "changed_since"})
	if undo.header.Get("X-Change-Set") != "" || undo.body["change_set"] != nil {
		t.Fatal("reverting revocation created a new change")
	}
	wantFields(t, s.call(t, a, "getShare", book, "", 200).body, closed.body)
	public := anonymousShare(t, s)
	for _, link := range []reply{opened, changed} {
		public.read(t, textField(t, link.body, "token"), "", 404)
	}
}

// Keep the raw bytes of the unknown-link response. Every later rejection
// must be identical, even for a photo that previously returned image bytes.
type shareReader struct {
	s       *site
	user    browser
	headers []string
	missing []byte
}

func anonymousShare(t *testing.T, s *site) shareReader {
	t.Helper()
	r := shareReader{s: s}
	_, r.missing = r.read(t, strings.Repeat("A", 43), "", 404)
	return r
}

func (r shareReader) read(t *testing.T, token, photo string, status int) (object, []byte) {
	t.Helper()
	op, path := "getPublicBook", token
	if photo != "" {
		op, path = "getPublicPhoto", token+"/"+photo
	}
	req := r.s.request(t, r.user, op, path, "", r.headers...)
	w := httptest.NewRecorder()
	r.s.handler.ServeHTTP(w, req)
	got := r.s.check(t, op, w, status)
	shareHeaders(t, got.header, op, status)
	if status == 404 {
		wantProblem(t, got, "not_found", nil)
		if r.missing != nil && !bytes.Equal(w.Body.Bytes(), r.missing) || got.header.Get("Content-Disposition") != "" {
			t.Fatalf("%s denial differs from unknown share", op)
		}
	}
	return got.body, w.Body.Bytes()
}

func shareHeaders(t *testing.T, h http.Header, op string, status int) {
	t.Helper()
	for header, value := range map[string]string{
		"X-Robots-Tag": "noindex", "Cache-Control": "no-store", "Referrer-Policy": "no-referrer",
	} {
		if len(h.Values(header)) != 1 || h.Get(header) != value {
			t.Fatalf("unexpected %s on %s status %d", header, op, status)
		}
	}
	for _, header := range []string{"Set-Cookie", "WWW-Authenticate", "X-Change-Set", "Location"} {
		if len(h.Values(header)) != 0 {
			t.Fatalf("public request returned %s", header)
		}
	}
}

func (r shareReader) rejected(t *testing.T, token, photo string) {
	t.Helper()
	r.read(t, token, "", 404)
	r.read(t, token, photo, 404)
}

func shareLogs(t *testing.T, s *site, private ...string) {
	t.Helper()
	logs := s.logs.String()
	for _, op := range []string{"getShare", "getPublicBook", "getPublicPhoto"} {
		_, route := s.route(t, op)
		if !strings.Contains(logs, `"route":"`+route+`"`) {
			t.Fatalf("missing %s access log", op)
		}
	}
	for _, str := range append(private, "示例之旅", "雾川", "星原", "团团", "阿树", "小禾", "https://example.org/", "_digest", "_nonce") {
		if str == "" || strings.Contains(logs, str) {
			t.Fatal("missing test marker or private data in access logs")
		}
	}
}

func newShareToken(t *testing.T, saved reply, prior ...string) string {
	t.Helper()
	token := textField(t, saved.body, "token")
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) != 32 || saved.body["url"] != "http://127.0.0.1:8080/s/"+token {
		t.Fatal("invalid share URL or token encoding")
	}
	for _, prev := range prior {
		if token == prev {
			t.Fatal("revoked token was reused")
		}
	}
	return token
}
