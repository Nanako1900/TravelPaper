//go:build integration

package contract_test

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/auth"
)

func (v *sdkVisit) tokenRequest(t *testing.T, form url.Values, want int) object {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), "POST", "/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	v.handler.ServeHTTP(w, req)
	var body object
	if w.Code != want || json.Unmarshal(w.Body.Bytes(), &body) != nil || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("token endpoint status %d, want %d and non-cacheable JSON", w.Code, want)
	}
	if want == 400 && (body["error"] != "invalid_grant" || len(body) != 1) {
		t.Fatal("rejected exchange disclosed grant information")
	}
	return body
}

// Reuse the SDK's registered client, leaving the code unexchanged.
func (v *sdkVisit) pendingGrant(t *testing.T, owner browser, existing string) (url.Values, string) {
	t.Helper()
	var client string
	if err := v.pool.QueryRow(t.Context(), "SELECT client_id::text FROM tp_ai_connections WHERE id=$1", existing).Scan(&client); err != nil {
		t.Fatal("SDK registration missing")
	}
	origin := v.local.URL
	verifier := rand.Text() + rand.Text()
	digest := sha256.Sum256([]byte(verifier))
	params := url.Values{"client_id": {client}, "redirect_uri": {returnAddress}, "resource": {origin + "/mcp"}, "response_type": {"code"}, "scope": {"mcp offline_access"}, "state": {rand.Text()}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(digest[:])}}
	browserConsent := consent{origin, v.local.Client(), owner, v.book}
	approved, err := browserConsent.approve(t.Context(), &auth.AuthorizationArgs{URL: origin + "/oauth/authorize?" + params.Encode()})
	if err != nil || approved.State != params.Get("state") || approved.Code == "" {
		t.Fatal("second authorization failed")
	}
	return url.Values{"grant_type": {"authorization_code"}, "client_id": {client}, "redirect_uri": {returnAddress}, "resource": {origin + "/mcp"}, "code": {approved.Code}, "code_verifier": {verifier}}, params.Get("state")
}

func TestOAuthHTTPReplayRevokesOriginalAndRotatedTokensOnlyForThatGrant(t *testing.T) {
	v := visit(t)
	existing := textField(t, v.grant(t), "id")
	grant, state := v.pendingGrant(t, v.owner, existing)
	client, verifier := grant.Get("client_id"), grant.Get("code_verifier")
	first := v.tokenRequest(t, grant, 200)
	refresh := url.Values{"client_id": {client}, "grant_type": {"refresh_token"}, "resource": {grant.Get("resource")}, "refresh_token": {textField(t, first, "refresh_token")}}
	next := v.tokenRequest(t, refresh, 200)
	grant.Set("code_verifier", rand.Text()+rand.Text())
	v.tokenRequest(t, grant, 400)
	for _, pair := range []object{first, next} {
		v.call(t, browser{}, "getBook", v.book, "", 200, "Authorization", "Bearer "+textField(t, pair, "access_token"))
	}
	grant.Set("code_verifier", verifier)
	v.tokenRequest(t, grant, 400)
	if textField(t, v.grant(t), "id") != existing {
		t.Fatal("replay removed another connection or left the compromised one usable")
	}
	for _, pair := range []object{first, next} {
		wantProblem(t, v.call(t, browser{}, "getBook", v.book, "", 401, "Authorization", "Bearer "+textField(t, pair, "access_token")), "unauthenticated", nil)
		refresh.Set("refresh_token", textField(t, pair, "refresh_token"))
		v.tokenRequest(t, refresh, 400)
	}
	v.call(t, browser{}, "getBook", v.book, "", 200, v.bearer()...)
	v.cleanLogs(t)
	for _, value := range []string{grant.Get("code"), verifier, state, client, textField(t, first, "access_token"), textField(t, first, "refresh_token"), textField(t, next, "access_token"), textField(t, next, "refresh_token")} {
		if strings.Contains(v.logs.String(), value) {
			t.Fatal("OAuth values leaked in access logs")
		}
	}
}
