package oauth

import (
	"crypto/rand"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestAuthorizationRejectsInvalidBindingsBeforeLogin(t *testing.T) {
	for _, tc := range []struct{ name, value, want string }{
		{"client_id", core.NewID(), "invalid_request"}, {"client_id", "", "invalid_request"},
		{"response_type", "token", "unsupported_response_type"}, {"response_type", "", "invalid_request"},
		{"redirect_uri", "", "invalid_request"}, {"redirect_uri", "https://client.example/return?from=%2f", "invalid_request"},
		{"redirect_uri", "https://other.example", "invalid_request"}, {"redirect_uri", callback + "&extra=1", "invalid_request"},
		{"resource", "", "invalid_target"}, {"resource", issuer, "invalid_target"},
		{"resource", resource + "/", "invalid_target"}, {"scope", "offline_access", "invalid_scope"},
		{"scope", "mcp read", "invalid_scope"}, {"scope", "mcp mcp", "invalid_scope"},
		{"code_challenge_method", "plain", "invalid_request"}, {"code_challenge_method", "", "invalid_request"},
		{"code_challenge", "", "invalid_request"}, {"code_challenge", strings.Repeat("a", 42), "invalid_request"},
		{"code_challenge", strings.Repeat("a", 43), "invalid_request"}, {"code_challenge", strings.Repeat("!", 43), "invalid_request"},
		{"state", "a\nb", "invalid_request"}, {"state", strings.Repeat("a", 1025), "invalid_request"},
		{"access_token", rand.Text(), "invalid_request"}, {"refresh_token", rand.Text(), "invalid_request"},
		{"code_verifier", rand.Text(), "invalid_request"}, {"client_secret", rand.Text(), "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setup()
			f.query.Set(tc.name, tc.value)
			r := httptest.NewRequestWithContext(t.Context(), "GET", "/oauth/authorize?"+f.query.Encode(), nil)
			expectError(t, f.run(r), 400, tc.want)
		})
	}
	f := setup()
	f.store.client.Refresh = false
	f.query.Set("scope", "mcp offline_access")
	expectError(t, f.authorize(t), 400, "invalid_scope")
	f.query.Del("scope")
	f.query.Add("client_id", f.store.client.ID)
	expectError(t, f.authorize(t), 400, "invalid_request")
}

func TestLoopbackRedirectAllowsOnlyPortChangeAtAuthorization(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "[::1]"} {
		f := setup()
		base := "http://" + host
		f.store.client.RedirectURIs = []string{base + ":1234/callback?from=%2F"}
		for _, bad := range []string{
			base + ":5678/other?from=%2F", base + ":5678/callback?from=%2f", base + ":5678/callback",
			"http://127.0.0.2:5678/callback?from=%2F", "http://localhost:5678/callback?from=%2F",
		} {
			f.query.Set("redirect_uri", bad)
			expectError(t, f.authorize(t), 400, "invalid_request")
		}
		uri := base + ":5678/callback?from=%2F"
		f.query.Set("redirect_uri", uri)
		w := f.authorize(t)
		if !strings.Contains(w.Body.String(), "这是本机地址") || !strings.Contains(w.Body.String(), host+":5678") {
			t.Fatal("native authorization must identify the chosen local callback")
		}
		form := formFor(t, w)
		result := callbackQuery(t, f.run(f.decision(t, form)), uri+"&")
		if result.Get("code") == "" || f.store.grant.RedirectURI != uri {
			t.Fatal("grant ignored chosen loopback port")
		}
	}
	f := setup()
	f.query.Del("redirect_uri")
	formFor(t, f.authorize(t))
	f.store.client.RedirectURIs = append(f.store.client.RedirectURIs, "https://other.example/callback")
	expectError(t, f.authorize(t), 400, "invalid_request")
}

func TestConsentPageEscapesDataAndRestrictsScripts(t *testing.T) {
	f := setup()
	f.store.client.Name = "示例之旅<script>"
	f.Actor.Account = &core.User{DisplayName: "阿树<em>"}
	f.Image.Records[core.Key{Kind: "book", ID: f.BookID}].Data["title"] = "示例之旅</label>"
	f.query.Set("scope", "offline_access mcp")
	w := f.authorize(t)
	formFor(t, w)
	html := w.Body.String()
	for _, want := range []string{
		"示例之旅&lt;script&gt;", "阿树&lt;em&gt;", "示例之旅&lt;/label&gt;", "client.example", "离线",
		`name="csrf-token" content="` + f.csrf + `"`, `name="access" value="read" checked`,
		`name="book_ids" value="` + f.BookID + `">`, `name="access" value="write">`,
		`name="can_create_books" value="true">`, `name="hold_changes" value="true">`,
		`disabled name="can_create_books"`, "createBooks.disabled", "createBooks.checked = false",
		"X-TP-CSRF", "fetch('/oauth/authorize'", "location.assign", "同意连接", "拒绝", "个人花费", "需同时选择“可以修改”",
	} {
		if !strings.Contains(html, want) {
			t.Fatal("missing escaped data, permission choice or submission control")
		}
	}
	for _, private := range []string{f.cookie.Value, f.query.Get("state"), f.query.Get("code_challenge"), f.proof,
		"示例之旅<script>", "阿树<em>", "示例之旅</label>", "/auth/dev-login", callback, "access_token", "refresh_token"} {
		if strings.Contains(html, private) {
			t.Fatal("private data or raw markup was rendered")
		}
	}
	if w.Header().Get("Content-Type") != "text/html; charset=utf-8" || w.Header().Get("Referrer-Policy") != "no-referrer" ||
		w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Frame-Options") != "DENY" ||
		w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("missing privacy headers or cross-origin consent")
	}
	csp := w.Header().Get("Content-Security-Policy")
	nonce := regexp.MustCompile(`<script nonce="([^"]+)">`).FindStringSubmatch(html)
	if len(nonce) != 2 || !strings.Contains(csp, "script-src 'nonce-"+nonce[1]+"'") ||
		!strings.Contains(csp, "frame-ancestors 'none'") || !strings.Contains(csp, "connect-src 'self'") ||
		strings.Contains(csp, "unsafe-inline") || strings.Contains(f.authorize(t).Body.String(), nonce[1]) {
		t.Fatal("expected a fresh CSP nonce and same-origin connections only")
	}
}

func TestConsentPersistsOnlyTheSelectedGrantAndConsumesOnce(t *testing.T) {
	f := setup()
	f.query.Set("scope", "offline_access mcp")
	form := formFor(t, f.authorize(t))
	form.Set("access", "write")
	form.Add("book_ids", f.BookID)
	form.Set("can_create_books", "true")
	form.Set("hold_changes", "true")
	cb := callbackQuery(t, f.run(f.decision(t, form)), callback+"&")
	g := f.store.grant
	if cb.Get("state") != f.query.Get("state") || cb.Has("error") || cb.Has("access_token") || cb.Has("refresh_token") ||
		cb.Get("code") == "" || sha256.Sum256([]byte(cb.Get("code"))) != f.store.code ||
		g.UserID != f.Actor.UserID || g.ClientID != f.store.client.ID || g.RedirectURI != callback ||
		g.Challenge != f.query.Get("code_challenge") || g.Scope != "mcp offline_access" ||
		len(g.BookIDs) != 1 || g.BookIDs[0] != f.BookID || !g.Write || !g.CanCreateBooks || !g.HoldChanges {
		t.Fatal("authorization code, callback parameters or stored choices do not match the consent")
	}
	expectError(t, f.run(f.decision(t, form)), 400, "invalid_request")
	if f.store.saves != 1 {
		t.Fatal("replayed consent saved another code")
	}
}

func TestDenyReturnsStateAndIssuerWithoutSavingACode(t *testing.T) {
	f := setup()
	form := formFor(t, f.authorize(t))
	form.Set("decision", "deny")
	result := callbackQuery(t, f.run(f.decision(t, form)), callback+"&")
	if result.Get("error") != "access_denied" || result.Has("code") || result.Get("state") != f.query.Get("state") || f.store.saves != 0 {
		t.Fatal("denied request issued a grant or lost the client's state")
	}
	form.Set("decision", "allow")
	expectError(t, f.run(f.decision(t, form)), 400, "invalid_request")
}

func TestLoginResumesOnlyForInitiatingBrowser(t *testing.T) {
	f := setup()
	start := httptest.NewRequestWithContext(t.Context(), "GET", "/oauth/authorize?"+f.query.Encode(), nil)
	first := f.run(start)
	login := first.Header().Get("Location")
	u, err := url.Parse(login)
	if err != nil || first.Code != 302 || !strings.HasPrefix(login, "/auth/login?return_to=") ||
		strings.Contains(login, "client.example") || strings.Contains(login, f.query.Get("code_challenge")) {
		t.Fatal("expected short, local login redirect")
	}
	ret := u.Query().Get("return_to")
	response := first.Result()
	defer func() { _ = response.Body.Close() }()
	cookies := response.Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteLaxMode ||
		cookies[0].Path != "/oauth/authorize" || cookies[0].MaxAge != 600 ||
		!strings.HasPrefix(ret, "/oauth/authorize?resume=") || strings.Contains(ret, cookies[0].Value) {
		t.Fatal("incorrectly bound login redirect or browser proof")
	}
	resume := httptest.NewRequestWithContext(t.Context(), "GET", ret, nil)
	resume.AddCookie(f.cookie)
	expectError(t, f.run(resume), 400, "invalid_request")
	wrong := resume.Clone(t.Context())
	wrong.AddCookie(browserCookie(rand.Text(), 600))
	expectError(t, f.run(wrong), 400, "invalid_request")
	resume.AddCookie(cookies[0])
	choice := formFor(t, f.run(resume))
	expectError(t, f.run(resume), 400, "invalid_request")
	result := callbackQuery(t, f.run(f.decision(t, choice)), callback+"&")
	if result.Get("state") != f.query.Get("state") || result.Get("code") == "" {
		t.Fatal("browser did not resume original grant")
	}
}

func TestDevLoginUsesWebsiteLoginAndReloadsBeforeConsent(t *testing.T) {
	f := setup()
	f.server.Development = true
	r := httptest.NewRequestWithContext(t.Context(), "GET", "/oauth/authorize?"+f.query.Encode(), nil)
	w := f.run(r)
	html := w.Body.String()
	if w.Code != 200 || !strings.Contains(html, "fetch('/auth/dev-login'") ||
		!strings.Contains(html, "JSON.stringify({name:data.get('name')})") || !strings.Contains(html, "location.reload()") ||
		strings.Contains(html, f.BookID) || strings.Contains(html, "request_id") || strings.Contains(html, f.csrf) {
		t.Fatal("logged-out development screen bypassed website login or displayed consent data")
	}
	if strings.Contains(html, "maxlength=") {
		t.Fatal("the browser must not truncate padded or non-BMP names before server validation")
	}
	r.AddCookie(f.cookie)
	formFor(t, f.run(r))
}

func TestPendingRequestsExpireAndRemainBounded(t *testing.T) {
	var pending requests
	now, proof, user := time.Now(), rand.Text(), core.NewID()
	a := authorization{grant: Grant{UserID: user}}
	id := pending.remember(a, proof, now)
	if _, ok := pending.consume(id, user, proof, now.Add(10*time.Minute)); ok {
		t.Fatal("expired request still usable")
	}
	for range 1023 {
		if pending.remember(a, proof, now) == "" {
			t.Fatal("request capacity exhausted too early")
		}
	}
	if pending.remember(a, proof, now) != "" || pending.remember(a, proof, now.Add(10*time.Minute)) == "" {
		t.Fatal("request limit not enforced or expired requests not reclaimed")
	}
}

func TestPendingRequestHasOnlyOneConcurrentConsumer(t *testing.T) {
	var pending requests
	now, proof, user := time.Now(), rand.Text(), core.NewID()
	id := pending.remember(authorization{grant: Grant{UserID: user}}, proof, now)
	var admitted atomic.Int32
	var group sync.WaitGroup
	for range 12 {
		group.Go(func() {
			if _, ok := pending.consume(id, user, proof, now); ok {
				admitted.Add(1)
			}
		})
	}
	group.Wait()
	if admitted.Load() != 1 {
		t.Fatal("request consumption was not atomic")
	}
}
