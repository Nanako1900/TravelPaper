//go:build integration

package contract_test

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/config"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestNativeDevLoginHasNoFallbackOrCookie(t *testing.T) {
	const good = `{"name":"阿树","client":"ios","device_name":"示例之旅"}`
	off := devSite(t)
	c := off.login(t, "阿树")
	off.call(t, browser{}, "devLogin", "", good, 404)
	off.call(t, c, "listAppSessions", "", "", 404)
	off.call(t, c, "revokeAppSession", core.NewID(), "", 404)
	nanakoWithApp(t, nativeSettings()).call(t, browser{}, "devLogin", "", good, 404)
	s := nativeDevSite(t)
	wantInvalid(t, s.call(t, browser{}, "devLogin", "?client=ios", `{"name":"阿树"}`, 400), "query")
	for _, input := range []string{
		`{"name":"阿树","device_name":"示例之旅"}`, `{"name":"阿树","client":"ios"}`,
		`{"name":"阿树","client":"other","device_name":"示例之旅"}`,
		`{"name":"阿树","client":"ios","device_name":"\u202etest"}`,
	} {
		r := s.call(t, browser{}, "devLogin", "", input, 400)
		if r.header.Get("Set-Cookie") != "" || r.header.Get("Location") != "" {
			t.Fatal("invalid dev App request downgraded to web login")
		}
	}
	wantInvalid(t, s.call(t, browser{}, "devLogin", "", good, 400, "Idempotency-Key", "sample"), "request")
	wantInvalid(t, s.call(t, c, "devLogin", "", good, 400), "request")
	var count int
	testdb.Require(t, s.pool.QueryRow(t.Context(), "SELECT (SELECT count(*) FROM tp_sessions)+(SELECT count(*) FROM tp_app_sessions)").Scan(&count))
	if count != 0 {
		t.Fatal("invalid dev login created a session")
	}
	token := appToken(t, s.call(t, browser{}, "devLogin", "", good, 200))
	wantFields(t, s.native(t, token, "getMe", "", "", 200).body, object{"display_name": "阿树", "csrf_token": "app"})
}

func TestNativeListOwnerPaginationCurrentAndRevocation(t *testing.T) {
	s := nativeDevSite(t)
	web := s.login(t, "阿树")
	first := s.nativeDev(t, "阿树", "设备一")
	second := s.nativeDev(t, "阿树", "设备二")
	other := s.nativeDev(t, "小禾", "设备三")
	list := s.native(t, first, "listAppSessions", "?limit=1", "", 200)
	newest := rowsOf(t, list.body, "items", 1)[0]
	id := textField(t, newest, "id")
	wantFields(t, newest, object{"current": false, "device_name": "设备二", "client": "ios"})
	wantFields(t, list.body, object{"next_cursor": id})
	tail := s.native(t, first, "listAppSessions", "?limit=1&cursor="+id, "", 200)
	oldest := rowsOf(t, tail.body, "items", 1)[0]
	wantFields(t, oldest, object{"current": true, "device_name": "设备一"})
	wantFields(t, tail.body, object{"next_cursor": nil})
	wantInvalid(t, s.native(t, first, "listAppSessions", "?limit=101", "", 400), "limit")
	webList := s.call(t, web, "listAppSessions", "", "", 200)
	for _, d := range rowsOf(t, webList.body, "items", 2) {
		wantFields(t, d, object{"current": false})
		if len(d) != 7 {
			t.Fatal("unexpected data in session metadata")
		}
	}
	for _, v := range []string{first, second, other} {
		if strings.Contains(fmt.Sprint(list, tail, webList), v) {
			t.Fatal("session management disclosed a credential")
		}
	}
	wantFields(t, rowsOf(t, s.native(t, other, "listAppSessions", "", "", 200).body, "items", 1)[0], object{"device_name": "设备三", "current": true})
	wantProblem(t, s.native(t, other, "revokeAppSession", id, "", 404), "not_found", nil)
	wantProblem(t, s.call(t, browser{token: web.token}, "revokeAppSession", id, "", 403), "forbidden", nil)
	wantInvalid(t, s.native(t, first, "revokeAppSession", id, "", 400, "If-Match", `"1"`), "If-Match")
	s.native(t, second, "getMe", "", "", 200)
	s.call(t, web, "revokeAppSession", id, "", 204)
	wantProblem(t, s.native(t, second, "getMe", "", "", 401), "unauthenticated", nil)
	wantProblem(t, s.call(t, web, "revokeAppSession", id, "", 404), "not_found", nil)
	s.native(t, first, "revokeAppSession", textField(t, oldest, "id"), "", 204)
	wantProblem(t, s.native(t, first, "getMe", "", "", 401), "unauthenticated", nil)
	rowsOf(t, s.call(t, web, "listAppSessions", "", "", 200).body, "items", 0)
	s.native(t, other, "getMe", "", "", 200)
}

func TestNativeCredentialSeparationAndCSRF(t *testing.T) {
	s := nativeDevSite(t)
	web := s.login(t, "阿树")
	token := s.nativeDev(t, "阿树", "设备一")
	noCSRF := browser{token: web.token}
	wantProblem(t, s.call(t, noCSRF, "createBook", "", exampleBook, 403), "forbidden", nil)
	wantProblem(t, s.call(t, noCSRF, "createBook", "", exampleBook, 403, "X-TP-CSRF", "app"), "forbidden", nil)
	for _, auth := range []string{"", "Bearer invalid", "Bearer " + web.token, "Bearer " + token, "Bearer tpapp." + core.RandomToken()} {
		for _, cookie := range []browser{noCSRF, web} {
			r := s.call(t, cookie, "createBook", "", exampleBook, 401, "Authorization", auth)
			wantProblem(t, r, "unauthenticated", nil)
			if r.header.Get("Set-Cookie") != "" {
				t.Fatal("authorization failure renewed browser session")
			}
		}
	}
	wantProblem(t, s.call(t, web, "logout", "", "", 401, "Authorization", "Bearer "+token), "unauthenticated", nil)
	wantProblem(t, s.call(t, browser{token: token}, "getMe", "", "", 401), "unauthenticated", nil)
	wantProblem(t, s.native(t, web.token, "getMe", "", "", 401), "unauthenticated", nil)
	wantProblem(t, s.native(t, web.token, "logout", "", "", 401), "unauthenticated", nil)
	wantProblem(t, s.native(t, token, "getMe", "", "", 401, "Authorization", "Bearer "+token), "unauthenticated", nil)
	wantProblem(t, s.native(t, token, "getMe", "?access_token="+token, "", 401), "unauthenticated", nil)
	rowsOf(t, s.call(t, web, "listBooks", "", "", 200).body, "items", 0)
	webMe := s.call(t, web, "getMe", "", "", 200)
	appMe := s.native(t, token, "getMe", "", "", 200)
	if webMe.body["id"] != appMe.body["id"] || webMe.body["csrf_token"] == "app" {
		t.Fatal("dev sessions must share an owner, not CSRF credentials")
	}
}

func TestNativeSessionCannotGrantOrUseMCPAndAIIsNotAPerson(t *testing.T) {
	v := visitWithApp(t, nativeSettings())
	token := v.nativeDev(t, "阿树", "设备一")
	mine := rowsOf(t, v.native(t, token, "listAppSessions", "", "", 200).body, "items", 1)[0]
	for _, tc := range []struct{ op, ids string }{{"listAppSessions", ""}, {"getMe", ""}, {"revokeAppSession", textField(t, mine, "id")}} {
		wantProblem(t, v.call(t, browser{}, tc.op, tc.ids, "", 403, v.bearer()...), "human_only", nil)
	}
	for _, tc := range []struct {
		route string
		want  int
		code  string
	}{
		{"/mcp", 401, "invalid_token"}, {"/oauth/authorize", 403, "access_denied"},
	} {
		for _, cookie := range []bool{false, true} {
			r := httptest.NewRequestWithContext(t.Context(), "POST", tc.route, strings.NewReader("decision=allow"))
			r.Header.Set("Authorization", "Bearer "+token)
			if cookie {
				r.Header.Set("Cookie", "tp_session="+v.owner.token)
				r.Header.Set("X-TP-CSRF", v.owner.csrf)
			}
			w := httptest.NewRecorder()
			v.handler.ServeHTTP(w, r)
			output := fmt.Sprint(w.Header(), w.Body.String())
			if w.Code != tc.want || !strings.Contains(output, tc.code) || w.Header().Get("Location") != "" ||
				w.Header().Get("Set-Cookie") != "" || strings.Contains(output, token) {
				t.Fatalf("%s status %d, expected rejection without session or redirect", tc.route, w.Code)
			}
		}
	}
	v.native(t, token, "getBook", v.book, "", 200)
	v.cleanLogs(t)
}

func TestNativeAssociationContainsOnlyInvitationRouteAndIgnoresSessions(t *testing.T) {
	const op = "appleAppSiteAssociation"
	off := nativeDevSite(t)
	wantProblem(t, off.call(t, browser{}, op, "", "", 404), "not_found", nil)
	const appID = "XXXXXXXXXX.org.example.app"
	s := newSite(t, config.Config{AuthMode: "dev", SessionSecret: rand.Text() + rand.Text(), App: &config.App{AssociationID: appID}})
	want := object{"applinks": object{"details": []any{object{"appIDs": []any{appID}, "components": []any{object{"/": "/join/*"}}}}}}
	for _, web := range []browser{{}, s.login(t, "阿树")} {
		r := s.call(t, web, op, "", "", 200, "Authorization", "Bearer invalid")
		if !reflect.DeepEqual(r.body, want) || r.header.Get("Content-Type") != "application/json" ||
			r.header.Get("Cache-Control") != "public, max-age=3600" || r.header.Get("Set-Cookie") != "" ||
			r.header.Get("Location") != "" || r.header.Get("Access-Control-Allow-Origin") != "" {
			t.Fatal("association not public, cacheable, and limited to invitations")
		}
	}
	head := s.request(t, browser{}, op, "", "")
	head.Method = http.MethodHead
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, head)
	if w.Code != 200 || w.Body.Len() != 0 || w.Header().Get("Cache-Control") != "public, max-age=3600" {
		t.Fatal("association HEAD did not match GET")
	}
}
