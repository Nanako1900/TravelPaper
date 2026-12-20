package oauth

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
)

// Run the unmodified SDK against the in-memory HTTP adapter. Never make
// outbound requests, even if a discovery response contains an unexpected URL.
type localTransport struct{ h http.Handler }

func (lt localTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer func() { _ = r.Body.Close() }()
	}
	if r.URL.Scheme+"://"+r.URL.Host != issuer {
		return nil, errors.New("unexpected OAuth origin")
	}
	w := httptest.NewRecorder()
	lt.h.ServeHTTP(w, r)
	return w.Result(), nil
}

func TestOfficialSDKDiscoveryThroughExchange(t *testing.T) {
	f := setup()
	f.store.client = Client{}
	const redirectURI = "http://127.0.0.1:9042/callback"
	client, err := auth.NewAuthorizationCodeHandler(&auth.AuthorizationCodeHandlerConfig{
		Client: &http.Client{Transport: localTransport{h: f.handler}}, RequestRefreshToken: true,
		DynamicClientRegistrationConfig: &auth.DynamicClientRegistrationConfig{
			Metadata: &oauthex.ClientRegistrationMetadata{
				ClientName: "示例之旅", RedirectURIs: []string{redirectURI},
				TokenEndpointAuthMethod: "none", GrantTypes: []string{"authorization_code", "refresh_token"},
			},
		},
		AuthorizationCodeFetcher: func(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
			u, parseErr := url.Parse(args.URL)
			if parseErr != nil || u.Scheme+"://"+u.Host+u.Path != issuer+"/oauth/authorize" {
				t.Fatal("SDK was sent an unrecognized authorization endpoint")
			}
			r := httptest.NewRequestWithContext(ctx, "GET", args.URL, nil)
			r.AddCookie(f.cookie)
			form := formFor(t, f.run(r))
			form.Set("book_ids", f.BookID)
			result := callbackQuery(t, f.run(f.decision(t, form)), redirectURI)
			return &auth.AuthorizationResult{
				Code: result.Get("code"), State: result.Get("state"), Iss: result.Get("iss"),
			}, nil
		},
	})
	if err != nil {
		t.Fatal("failed to configure SDK client")
	}
	ctx := t.Context()
	r := httptest.NewRequestWithContext(ctx, "POST", resource, nil)
	response := &http.Response{StatusCode: 401, Body: http.NoBody, Header: make(http.Header)}
	response.Header.Set("WWW-Authenticate", `Bearer resource_metadata="`+issuer+`/.well-known/oauth-protected-resource/mcp", scope="mcp"`)
	if err = client.Authorize(ctx, r, response); err != nil {
		t.Fatalf("SDK OAuth flow failed (%T)", err)
	}
	source, err := client.TokenSource(ctx)
	if err != nil || source == nil {
		t.Fatal("no SDK token source")
	}
	token, err := source.Token()
	if err != nil || token.TokenType != "Bearer" || token.AccessToken == "" || token.RefreshToken == "" ||
		sha256.Sum256([]byte(token.AccessToken)) != f.store.pair.Access ||
		sha256.Sum256([]byte(token.RefreshToken)) != f.store.pair.Refresh ||
		f.store.grant.Scope != offlineScope || len(f.store.grant.BookIDs) != 1 || f.store.grant.BookIDs[0] != f.BookID {
		t.Fatal("SDK token or approved scope mismatch")
	}
}
