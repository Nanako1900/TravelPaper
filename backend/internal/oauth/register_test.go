package oauth

import (
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestMetadataUsesConfiguredIssuerAndRestrictsScopes(t *testing.T) {
	f := setup()
	for _, suffix := range []string{"/mcp", ""} {
		r := httptest.NewRequestWithContext(t.Context(), "GET", "/.well-known/oauth-protected-resource"+suffix, nil)
		r.Host = "other.example"
		w := f.run(r)
		d := object(t, w, 200)
		if d.String("resource") != resource || !reflect.DeepEqual(d["authorization_servers"], []any{issuer}) ||
			!reflect.DeepEqual(d["scopes_supported"], []any{"mcp"}) ||
			!reflect.DeepEqual(d["bearer_methods_supported"], []any{"header"}) ||
			w.Header().Get("Access-Control-Allow-Origin") != "*" {
			t.Fatal("resource discovery must advertise just this resource, issuer, mcp and header authentication")
		}
	}
	r := httptest.NewRequestWithContext(t.Context(), "GET", "/.well-known/oauth-authorization-server", nil)
	r.Host = "other.example"
	d := object(t, f.run(r), 200)
	want := core.Data{
		"issuer": issuer, "authorization_endpoint": issuer + "/oauth/authorize",
		"registration_endpoint": issuer + "/oauth/register", "token_endpoint": issuer + "/oauth/token",
		"revocation_endpoint": issuer + "/oauth/revoke", "token_endpoint_auth_methods_supported": []any{"none"},
		"revocation_endpoint_auth_methods_supported": []any{"none"}, "response_types_supported": []any{"code"},
		"grant_types_supported": []any{"authorization_code", "refresh_token"}, "response_modes_supported": []any{"query"},
		"scopes_supported": []any{"mcp", "offline_access"}, "code_challenge_methods_supported": []any{"S256"},
		"authorization_response_iss_parameter_supported": true,
	}
	if !reflect.DeepEqual(d, want) {
		t.Fatal("unexpected authorization server metadata")
	}
}

func (f *flow) register(t *testing.T, d core.Data) *httptest.ResponseRecorder {
	return f.run(postRequest(t, "/oauth/register", "application/json", stringJSON(t, d)))
}

func metadata() core.Data {
	return core.Data{
		"redirect_uris": []string{callback}, "client_name": "示例之旅", "token_endpoint_auth_method": "none",
		"response_types": []string{"code"}, "grant_types": []string{"authorization_code", "refresh_token"},
	}
}

func TestPublicRegistrationKeepsOnlyApprovedMetadata(t *testing.T) {
	f := setup()
	input := metadata()
	input["logo_uri"] = "https://other.example/logo"
	input["client_id"] = core.NewID()
	input["redirect_uris"] = []string{callback, "http://127.0.0.1:9123/cb", "http://[::1]/cb", "http://localhost:9212/cb"}
	w := f.register(t, input)
	result := object(t, w, 201)
	c := f.store.client
	if !core.ValidID(c.ID) || c.ID == input["client_id"] || result.String("client_id") != c.ID ||
		result.String("client_name") != "示例之旅" || c.Name != "示例之旅" || !c.Refresh ||
		!reflect.DeepEqual(c.RedirectURIs, input["redirect_uris"]) || result.String("token_endpoint_auth_method") != "none" ||
		result.String("scope") != offlineScope || !reflect.DeepEqual(result["response_types"], []any{"code"}) ||
		!reflect.DeepEqual(result["grant_types"], []any{"authorization_code", "refresh_token"}) ||
		strings.Contains(w.Body.String(), "other.example") || strings.Contains(w.Body.String(), "client_secret") {
		t.Fatal("server returned or stored unapproved registration metadata")
	}
	w = f.register(t, core.Data{"redirect_uris": []string{callback}})
	result = object(t, w, 201)
	if result.String("client_name") == "" || result.String("scope") != "mcp" || f.store.client.Refresh ||
		!reflect.DeepEqual(result["grant_types"], []any{"authorization_code"}) {
		t.Fatal("minimal public registration should default to authorization_code without refresh")
	}
}

func TestRejectInvalidClientMetadata(t *testing.T) {
	for _, tc := range []struct {
		field string
		value any
	}{
		{"client_name", nil}, {"client_name", "  "}, {"client_name", strings.Repeat("团", 121)},
		{"client_name", "团\n团"}, {"client_name", "示例\u202e之旅"},
		{"token_endpoint_auth_method", "client_secret_basic"}, {"token_endpoint_auth_method", nil},
		{"client_secret", nil}, {"response_types", []string{"token"}}, {"response_types", []string{"code", "code"}},
		{"grant_types", []string{"refresh_token"}}, {"grant_types", []string{"authorization_code", "implicit"}},
		{"grant_types", nil}, {"grant_types", []string{"authorization_code", "refresh_token", "refresh_token"}},
		{"scope", "mcp read"}, {"scope", false},
	} {
		t.Run(tc.field, func(t *testing.T) {
			f := setup()
			client := f.store.client.ID
			input := metadata()
			input[tc.field] = tc.value
			expectError(t, f.register(t, input), 400, "invalid_client_metadata")
			if f.store.client.ID != client {
				t.Fatal("invalid registration was stored")
			}
		})
	}
}

func TestRejectUnsafeRedirectRegistration(t *testing.T) {
	f := setup()
	c := f.store.client
	for _, bad := range []string{
		"", "/local", "//client.example/cb", "http://client.example/cb", "http://localhost.example",
		"http://127.0.0.1@client.example", "https://user@client.example/cb", "https://client.example/cb#",
		"https://client.example/cb#state", "https://client.example/cb?%63ode=x", "https://client.example/cb?iss=x",
		"https://client.example/cb?access_token=x", "https://client.example:0/cb", "http://localhost:65536/cb",
		"https://client.example:/cb", "https://client.example/cb?x=a;b", "https://*.example/cb", "http://[::2]/cb", "http://[localhost]/cb", "http://[127.0.0.1]/cb", "http://127.0.0.1\\cb",
		"https://client.example/\n", "https://client.example/space here", "https://client.example/" + strings.Repeat("a", 2048),
	} {
		input := metadata()
		input["redirect_uris"] = []string{callback, bad}
		expectError(t, f.register(t, input), 400, "invalid_redirect_uri")
	}
	for _, bad := range []any{nil, callback, []any{}, []any{nil}, []string{callback, callback}} {
		input := metadata()
		input["redirect_uris"] = bad
		expectError(t, f.register(t, input), 400, "invalid_redirect_uri")
	}
	if !reflect.DeepEqual(f.store.client, c) {
		t.Fatal("unsafe callback saved")
	}
}

func TestRegistrationLimitsAndTransport(t *testing.T) {
	f := setup()
	for _, raw := range []string{
		`{"redirect_uris":["https://client.example"],"redirect_uris":["https://client.example"]}`,
		strings.Repeat(" ", 16<<10) + stringJSON(t, metadata()),
		stringJSON(t, metadata()) + "{}",
	} {
		expectError(t, f.run(postRequest(t, "/oauth/register", "application/json", raw)), 400, "invalid_client_metadata")
	}
	expectError(t, f.run(postRequest(t, "/oauth/register", "text/plain", stringJSON(t, metadata()))), 400, "invalid_client_metadata")
	for range 12 {
		object(t, f.register(t, metadata()), 201)
	}
	before := f.store.client.ID
	limited := f.register(t, metadata())
	expectError(t, limited, 429, "temporarily_unavailable")
	if limited.Header().Get("Retry-After") != "6" || f.store.client.ID != before {
		t.Fatal("registration limit failed to defer the write")
	}
}

func TestRegistrationScopeRestrictsRefresh(t *testing.T) {
	f := setup()
	input := metadata()
	input["scope"] = "mcp"
	response := object(t, f.register(t, input), 201)
	if f.store.client.Refresh || response.String("scope") != "mcp" || !reflect.DeepEqual(response["grant_types"], []any{"authorization_code"}) {
		t.Fatal("DCR scope should restrict offline access")
	}
	input["scope"] = "mcp offline_access"
	input["grant_types"] = []string{"authorization_code"}
	expectError(t, f.register(t, input), 400, "invalid_client_metadata")
	input = metadata()
	input["software_statement"] = "not-approved"
	expectError(t, f.register(t, input), 400, "unapproved_software_statement")
}
