package oauth

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

func TestDefaultConsentIsEmptyReadOnlyAndOnline(t *testing.T) {
	f := setup()
	f.query.Del("state")
	form := f.approve(t)
	g := f.store.grant
	if len(g.BookIDs) != 0 || g.Write || g.CanCreateBooks || g.HoldChanges || g.Scope != "mcp" {
		t.Fatal("missing choices must not expand default permissions")
	}
	form.Del("redirect_uri")
	w := f.token(t, form)
	response := object(t, w, 200)
	if response.String("token_type") != "Bearer" || response.String("scope") != "mcp" ||
		response["expires_in"] != float64(3600) || response.String("access_token") == "" ||
		sha256.Sum256([]byte(response.String("access_token"))) != f.store.pair.Access ||
		response["refresh_token"] != nil || len(response) != 4 ||
		w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Pragma") != "no-cache" ||
		w.Header().Get("Location") != "" {
		t.Fatal("unexpected access token, scope or caching headers")
	}
	expectError(t, f.token(t, form), 400, "invalid_grant")
}

func TestTokenRequiresOriginalClientResourceCallbackAndS256(t *testing.T) {
	f := setup()
	form := f.approve(t)
	for _, tc := range []struct{ key, value, want string }{
		{"client_id", core.NewID(), "invalid_grant"}, {"client_id", "", "invalid_request"},
		{"client_id", "invalid", "invalid_client"}, {"client_secret", rand.Text(), "invalid_client"},
		{"resource", issuer, "invalid_target"}, {"resource", "", "invalid_target"},
		{"redirect_uri", "https://client.example/return?from=%2f", "invalid_grant"},
		{"redirect_uri", "https://other.example/cb", "invalid_grant"}, {"redirect_uri", "", "invalid_request"},
		{"code", rand.Text(), "invalid_grant"}, {"code", "", "invalid_request"},
		{"code_verifier", rand.Text() + rand.Text(), "invalid_grant"}, {"code_verifier", "", "invalid_request"},
		{"code_verifier", strings.Repeat("a", 42), "invalid_request"}, {"code_verifier", strings.Repeat("x", 129), "invalid_request"},
		{"code_verifier", strings.Repeat("!", 43), "invalid_request"}, {"scope", "other", "invalid_scope"},
		{"grant_type", "password", "unsupported_grant_type"}, {"grant_type", "", "invalid_request"},
		{"refresh_token", rand.Text(), "invalid_request"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			q := url.Values{}
			for k, v := range form {
				q.Set(k, v[0])
			}
			q.Set(tc.key, tc.value)
			expectError(t, f.token(t, q), 400, tc.want)
		})
	}
	if f.store.pair != (Pair{}) {
		t.Fatal("an invalid proof resulted in issuance")
	}
	// A client cannot request offline access for an online code at exchange.
	form.Set("scope", "mcp offline_access")
	result := object(t, f.token(t, form), 200)
	if result["refresh_token"] != nil || result.String("scope") != "mcp" {
		t.Fatal("token request expanded the approved scope")
	}
}

func TestTokenFormRejectsAmbiguousInputsAndSecretAuthentication(t *testing.T) {
	f := setup()
	form := f.approve(t)
	for _, r := range []*http.Request{
		postRequest(t, "/oauth/token", "text/plain", form.Encode()),
		postRequest(t, "/oauth/token", formType+"; charset=iso-8859-1", form.Encode()),
		postRequest(t, "/oauth/token", formType, form.Encode()+"&code="+form.Get("code")),
		postRequest(t, "/oauth/token", formType, form.Encode()+"&resource="+url.QueryEscape(resource)),
		postRequest(t, "/oauth/token", formType, form.Encode()+"&extra=%zz"),
		postRequest(t, "/oauth/token", formType, form.Encode()+"&extra="+strings.Repeat("x", 16<<10)),
		postRequest(t, "/oauth/token?code=bad", formType, form.Encode()),
	} {
		expectError(t, f.run(r), 400, "invalid_request")
	}
	r := postRequest(t, "/oauth/token", formType, form.Encode())
	r.SetBasicAuth(form.Get("client_id"), rand.Text())
	w := f.run(r)
	expectError(t, w, 401, "invalid_client")
	if w.Header().Get("WWW-Authenticate") != "Basic" {
		t.Fatal("missing authentication challenge")
	}
	form.Set("custom_extension", "yes")
	object(t, f.token(t, form), 200)
}

func TestRefreshRotatesBothDigestsAndRejectsReplay(t *testing.T) {
	f := setup()
	f.query.Set("scope", "mcp offline_access")
	issued := object(t, f.token(t, f.approve(t)), 200)
	before := f.store.pair
	refresh := issued.String("refresh_token")
	if issued.String("scope") != "mcp offline_access" || sha256.Sum256([]byte(refresh)) != before.Refresh ||
		refresh == "" || before.Access == before.Refresh {
		t.Fatal("offline access requires two independent tokens")
	}
	form := url.Values{"client_id": {f.store.client.ID}, "grant_type": {"refresh_token"}, "refresh_token": {refresh}, "resource": {resource}}
	for _, tc := range []struct{ key, value, want string }{
		{"client_id", core.NewID(), "invalid_grant"}, {"resource", "", "invalid_target"},
		{"resource", issuer + "/other", "invalid_target"}, {"scope", "other", "invalid_scope"},
		{"refresh_token", issued.String("access_token"), "invalid_grant"}, {"refresh_token", "", "invalid_request"},
		{"code", rand.Text(), "invalid_request"}, {"code_verifier", f.proof, "invalid_request"},
	} {
		orig := form[tc.key]
		form.Set(tc.key, tc.value)
		expectError(t, f.token(t, form), 400, tc.want)
		if orig == nil {
			form.Del(tc.key)
		} else {
			form[tc.key] = orig
		}
	}
	rotated := object(t, f.token(t, form), 200)
	after := f.store.pair
	if after.Access == before.Access || after.Refresh == before.Refresh || after.Access == after.Refresh ||
		sha256.Sum256([]byte(rotated.String("access_token"))) != after.Access ||
		sha256.Sum256([]byte(rotated.String("refresh_token"))) != after.Refresh ||
		rotated.String("scope") != "mcp offline_access" {
		t.Fatal("expected new access and refresh token digests")
	}
	expectError(t, f.token(t, form), 400, "invalid_grant")
}

func TestRevokeHonorsClientBindingAndConcealsValidity(t *testing.T) {
	for _, kind := range []string{"access_token", "refresh_token"} {
		t.Run(kind, func(t *testing.T) {
			f := setup()
			f.query.Set("scope", "mcp offline_access")
			issued := object(t, f.token(t, f.approve(t)), 200)
			before := f.store.pair
			form := url.Values{"client_id": {core.NewID()}, "token": {issued.String(kind)}, "token_type_hint": {"unknown"}}
			revoke := func() {
				w := f.run(postRequest(t, "/oauth/revoke", formType, form.Encode()))
				if w.Code != 200 || w.Body.Len() != 0 {
					t.Fatal("revocation response revealed token validity")
				}
			}
			revoke()
			form.Set("client_id", f.store.client.ID)
			form.Set("token", rand.Text())
			revoke()
			if f.store.pair != before {
				t.Fatal("wrong client or token revoked a valid grant")
			}
			form.Set("token", issued.String(kind))
			revoke()
			if f.store.pair != (Pair{}) {
				t.Fatal("matching token failed to revoke the grant")
			}
			revoke()
			form.Del("token")
			expectError(t, f.run(postRequest(t, "/oauth/revoke", formType, form.Encode())), 400, "invalid_request")
		})
	}
}

func TestOAuthErrorsAndLogsDoNotExposePrivateData(t *testing.T) {
	f := setup()
	form := f.approve(t)
	var logs bytes.Buffer
	srv, err := server.New("", "", diagnostic.New(&logs, slog.LevelInfo, "", ""), nil, func(routes *server.Routes) {
		routes.HandleRaw("POST", "/oauth/token", f.handler, server.Limits{})
	})
	if err != nil {
		t.Fatal(err)
	}
	f.handler = srv.Handler
	private := rand.Text()
	f.store.fail = errors.New(private)
	w := f.token(t, form)
	expectError(t, w, 500, "server_error")
	if id := w.Header().Get("X-Request-ID"); id == "" || !strings.Contains(logs.String(), id) ||
		!strings.Contains(logs.String(), "issue tokens") {
		t.Fatal("diagnostic failure must include the request ID and a safe operation")
	}
	for _, raw := range []string{form.Get("code"), f.proof, private, f.store.client.ID} {
		if strings.Contains(logs.String()+w.Body.String(), raw) {
			t.Fatal("private OAuth data reached response or logs")
		}
	}
}

func TestSuccessfulFlowLogsOnlyRoutesAndSafeRequestMetadata(t *testing.T) {
	f := setup()
	f.query.Set("scope", offlineScope)
	var logs bytes.Buffer
	srv, err := server.New("", "", diagnostic.New(&logs, slog.LevelInfo, "", ""), nil, func(routes *server.Routes) {
		routes.HandleRaw("GET", "/oauth/authorize", f.handler, server.Limits{})
		for _, path := range []string{"/oauth/authorize", "/oauth/token", "/oauth/revoke"} {
			routes.HandleRaw("POST", path, f.handler, server.Limits{})
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	f.handler = srv.Handler
	exchange := f.approve(t)
	first := object(t, f.token(t, exchange), 200)
	refresh := url.Values{
		"client_id": {f.store.client.ID}, "grant_type": {"refresh_token"},
		"refresh_token": {first.String("refresh_token")}, "resource": {resource},
	}
	second := object(t, f.token(t, refresh), 200)
	revoke := url.Values{"client_id": {f.store.client.ID}, "token": {second.String("access_token")}}
	if w := f.run(postRequest(t, "/oauth/revoke", formType, revoke.Encode())); w.Code != 200 {
		t.Fatal("revocation failed")
	}
	if strings.Count(logs.String(), `"msg":"access"`) != 5 {
		t.Fatal("expected five request logs")
	}
	for _, raw := range []string{
		f.cookie.Value, f.csrf, f.proof, f.query.Get("state"), f.query.Get("code_challenge"),
		exchange.Get("code"), first.String("access_token"), first.String("refresh_token"),
		second.String("access_token"), second.String("refresh_token"), f.store.client.Name,
	} {
		if raw == "" || strings.Contains(logs.String(), raw) {
			t.Fatal("missing test datum or private grant data present in logs")
		}
	}
}
