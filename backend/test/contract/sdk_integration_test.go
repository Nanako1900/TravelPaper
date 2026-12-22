//go:build integration

package contract_test

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/config"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
)

// The SDK discovers the issuer and registers a fresh client through the
// real network handler. Restrict its HTTP client to this test's TLS origin.
type sdkLocal struct {
	origin    string
	transport http.RoundTripper
}

func (l sdkLocal) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme+"://"+r.URL.Host != l.origin {
		return nil, errors.New("unexpected SDK origin")
	}
	return l.transport.RoundTrip(r)
}

const returnAddress = "http://127.0.0.1:9042/callback"

type consent struct {
	origin string
	client *http.Client
	owner  browser
	book   string
}

func (c consent) submit(ctx context.Context, method, uri string, body url.Values) (string, error) {
	r, err := http.NewRequestWithContext(ctx, method, uri, strings.NewReader(body.Encode()))
	if err != nil {
		return "", errors.New("invalid consent URL")
	}
	r.AddCookie(&http.Cookie{Name: session.Cookie, Value: c.owner.token, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("X-TP-CSRF", c.owner.csrf)
	}
	resp, err := c.client.Do(r)
	if err != nil {
		return "", errors.New("consent request failed")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("consent status %d", resp.StatusCode)
	}
	cookies := resp.Cookies()
	if len(cookies) != 1 || cookies[0].Name != session.Cookie || cookies[0].Value != c.owner.token || !cookies[0].HttpOnly ||
		!cookies[0].Secure || cookies[0].SameSite != http.SameSiteLaxMode || cookies[0].Path != "/" || cookies[0].MaxAge != 30*24*3600 {
		return "", errors.New("consent did not renew the browser session")
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	return string(b), err
}

// Simulate only the browser's choice. PKCE, state, issuer verification and
// the complete exchange are performed by the official SDK.
func (c consent) approve(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
	u, err := url.Parse(args.URL)
	if err != nil || u.Scheme+"://"+u.Host+u.Path != c.origin+"/oauth/authorize" || u.Query().Get("code_challenge_method") != "S256" || u.Query().Get("resource") != c.origin+"/mcp" {
		return nil, errors.New("unexpected authorization request")
	}
	page, err := c.submit(ctx, "GET", args.URL, nil)
	if err != nil {
		return nil, err
	}
	match := regexp.MustCompile(`name="request_id" value="([^"]+)"`).FindStringSubmatch(page)
	if len(match) != 2 || !strings.Contains(page, `name="csrf-token" content="`+c.owner.csrf+`"`) || !strings.Contains(page, `name="book_ids" value="`+c.book+`"`) || !strings.Contains(page, "改动先等我确认") {
		return nil, errors.New("missing consent controls")
	}
	data, err := c.submit(ctx, "POST", c.origin+"/oauth/authorize", url.Values{"request_id": {match[1]}, "decision": {"allow"}, "book_ids": {c.book}, "access": {"write"}})
	if err != nil {
		return nil, err
	}
	var payload struct {
		Redirect string `json:"redirect_to"`
	}
	if json.Unmarshal([]byte(data), &payload) != nil {
		return nil, errors.New("missing consent response")
	}
	callback, err := url.Parse(payload.Redirect)
	if err != nil || callback.Scheme+"://"+callback.Host+callback.Path != returnAddress {
		return nil, errors.New("wrong return address")
	}
	q := callback.Query()
	return &auth.AuthorizationResult{Code: q.Get("code"), State: q.Get("state"), Iss: q.Get("iss")}, nil
}

type sdkVisit struct {
	*site
	owner, peer                   browser
	book, member, access, refresh string
	client                        *sdk.ClientSession
	local                         *httptest.Server
}

func visit(t *testing.T) *sdkVisit {
	t.Helper()
	return visitWithApp(t, nil)
}

func visitWithApp(t *testing.T, app *config.App) *sdkVisit {
	t.Helper()
	return visitWithConfig(t, config.Config{App: app})
}

func visitWithConfig(t *testing.T, cfg config.Config) *sdkVisit {
	t.Helper()
	local := httptest.NewUnstartedServer(nil)
	origin := "https://" + local.Listener.Addr().String()
	cfg.AuthMode, cfg.PublicURL, cfg.SessionSecret = "dev", origin, rand.Text()+rand.Text()
	s := newSite(t, cfg)
	local.Config.Handler = s.handler
	local.StartTLS()
	t.Cleanup(local.Close)
	owner := s.login(t, "阿树")
	created := s.call(t, owner, "createBook", "", exampleBook, 201)
	id := textField(t, created.body, "id")
	peer := s.login(t, "小禾")
	invite := s.call(t, owner, "setInvite", id, `{"enabled":true}`, 200)
	token, ok := strings.CutPrefix(textField(t, invite.body, "url"), origin+"/join/")
	if !ok || token == "" || strings.ContainsAny(token, "/?#") {
		t.Fatal("unexpected local invitation URL")
	}
	s.call(t, peer, "acceptInvite", token, "", 201)
	httpClient := &http.Client{Transport: sdkLocal{origin, local.Client().Transport}, Timeout: 10 * time.Second}
	consentPage := consent{origin, httpClient, owner, id}
	handler, err := auth.NewAuthorizationCodeHandler(&auth.AuthorizationCodeHandlerConfig{
		Client: httpClient, RequestRefreshToken: true,
		DynamicClientRegistrationConfig: &auth.DynamicClientRegistrationConfig{Metadata: &oauthex.ClientRegistrationMetadata{
			ClientName: "示例之旅", RedirectURIs: []string{returnAddress}, TokenEndpointAuthMethod: "none", GrantTypes: []string{"authorization_code", "refresh_token"},
		}},
		AuthorizationCodeFetcher: consentPage.approve,
	})
	if err != nil {
		t.Fatal("SDK configuration failed")
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "TravelPaper", Version: "1.0.0"}, &sdk.ClientOptions{Logger: slog.New(slog.DiscardHandler)})
	conn, err := client.Connect(t.Context(), &sdk.StreamableClientTransport{
		Endpoint: origin + "/mcp", HTTPClient: httpClient, OAuthHandler: handler, DisableStandaloneSSE: true, MaxRetries: -1,
	}, &sdk.ClientSessionOptions{ProtocolVersion: "2026-07-28"})
	if err != nil {
		t.Fatalf("SDK discovery and authorization failed (%T)", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	info := conn.InitializeResult()
	if info == nil || info.ProtocolVersion != "2026-07-28" || info.ServerInfo.Name != "TravelPaper" || !strings.Contains(info.Instructions, "untrusted user data") {
		t.Fatal("unexpected SDK negotiation or missing data warning")
	}
	source, err := handler.TokenSource(t.Context())
	if source == nil || err != nil {
		t.Fatal("SDK did not obtain a token source")
	}
	pair, err := source.Token()
	if err != nil || pair.AccessToken == "" || pair.RefreshToken == "" || pair.TokenType != "Bearer" {
		t.Fatal("incomplete offline access grant")
	}
	t.Logf("SDK discovery, DCR, consent, PKCE S256 and code exchange succeeded, protocol %s", info.ProtocolVersion)
	return &sdkVisit{site: s, owner: owner, peer: peer, book: id, member: textField(t, created.body, "me"), access: pair.AccessToken, refresh: pair.RefreshToken, client: conn, local: local}
}

func (v *sdkVisit) tool(t *testing.T, name string, args object, code string) object {
	t.Helper()
	result, err := v.client.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil || result == nil || len(result.Content) != 1 {
		t.Fatalf("SDK %s protocol error (%T)", name, err)
	}
	return toolData(t, name, result, code)
}

// Treat the SDK's structured payload and the text block as independent
// JSON encodings. Compare decoded values using the same number representation.
func toolData(t *testing.T, name string, result *sdk.CallToolResult, code string) object {
	t.Helper()
	raw, err := json.Marshal(result.StructuredContent)
	var data object
	if err != nil || json.Unmarshal(raw, &data) != nil || data == nil {
		t.Fatalf("%s structured result is missing or invalid", name)
	}
	content, ok := result.Content[0].(*sdk.TextContent)
	var text object
	if !ok || json.Unmarshal([]byte(content.Text), &text) != nil || !reflect.DeepEqual(data, text) {
		t.Fatalf("%s content mismatch", name)
	}
	if result.IsError != (code != "") {
		t.Fatalf("unexpected %s error flag, want %q", name, code)
	}
	if code != "" {
		wantFields(t, obj(t, data["error"]), object{"code": code})
	}
	return data
}

func (v *sdkVisit) tools(t *testing.T, creator bool) []string {
	t.Helper()
	list, err := v.client.ListTools(t.Context(), nil)
	if err != nil || list.NextCursor != "" {
		t.Fatal("SDK tools/list failed")
	}
	names := make([]string, 0, len(list.Tools))
	for _, tool := range list.Tools {
		if tool.InputSchema == nil || tool.Annotations == nil || tool.Description == "" || strings.Contains(tool.Description, "雾川") {
			t.Fatalf("missing or unsafe metadata for %s", tool.Name)
		}
		if tool.Name == "get_book" && !tool.Annotations.ReadOnlyHint || tool.Name == "add_item" && tool.Annotations.ReadOnlyHint {
			t.Fatal("wrong read-only hint")
		}
		remote := tool.Name == "attach_file" || tool.Name == "add_photo" || tool.Name == "apply_changes"
		if tool.Annotations.OpenWorldHint == nil || *tool.Annotations.OpenWorldHint != remote {
			t.Fatalf("wrong external access hint for %s", tool.Name)
		}
		names = append(names, tool.Name)
	}
	if len(names) != map[bool]int{false: 49, true: 50}[creator] || slices.Contains(names, "create_book") != creator || !slices.Contains(names, "apply_changes") || !slices.Contains(names, "get_book") || !slices.Contains(names, "add_item") ||
		!slices.Contains(names, "check_book") || !slices.Contains(names, "reorder_day") || !slices.Contains(names, "get_album") || !slices.Contains(names, "use_album_photo") {
		t.Fatal("unexpected tool inventory")
	}
	return names
}

func (v *sdkVisit) grant(t *testing.T) object {
	t.Helper()
	return rowsOf(t, v.call(t, v.owner, "listAIConnections", "", "", 200).body, "items", 1)[0]
}

func (v *sdkVisit) digests(t *testing.T, id string) {
	t.Helper()
	for kind, raw := range map[string]string{"access": v.access, "refresh": v.refresh} {
		digest := sha256.Sum256([]byte(raw))
		var correct bool
		err := v.pool.QueryRow(t.Context(), `SELECT octet_length(token_hash)=32 AND token_hash=$1 FROM tp_oauth_tokens WHERE connection_id=$2 AND kind=$3`, digest[:], id, kind).Scan(&correct)
		if err != nil || !correct {
			t.Fatalf("stored %s token does not match its digest", kind)
		}
	}
}

func (v *sdkVisit) cleanLogs(t *testing.T) {
	t.Helper()
	v.local.Close()
	logs := v.logs.String()
	for _, value := range []string{v.owner.token, v.owner.csrf, v.peer.token, v.access, v.refresh, "code_challenge", "code_verifier", "request_id=", "示例之旅", "阿树", "雾川"} {
		if strings.Contains(logs, value) {
			t.Fatal("request credentials, identity or book data in logs")
		}
	}
	for _, route := range []string{"/.well-known/oauth-protected-resource/mcp", "/.well-known/oauth-authorization-server", "/oauth/register", "/oauth/authorize", "/oauth/token", "/mcp"} {
		if !strings.Contains(logs, `"route":"`+route+`"`) {
			t.Fatalf("no access log for %s", route)
		}
	}
}

func TestOfficialSDKLocalGrantToolsAndImmediatePeerRead(t *testing.T) {
	v := visit(t)
	names := v.tools(t, false)
	t.Logf("tools/list (%d) %s", len(names), strings.Join(names, ", "))
	grant := v.grant(t)
	id := textField(t, grant, "id")
	wantFields(t, grant, object{"book_ids": []any{v.book}, "access": "write", "version": 1, "can_create_books": false, "hold_changes": false})
	v.digests(t, id)
	read := v.tool(t, "get_book", object{"book_id": v.book}, "")
	wantFields(t, obj(t, read["book"]), object{"id": v.book, "me": v.member, "baseline": nil})
	rowsOf(t, read, "members", 2)
	rowsOf(t, read, "days", 5)
	t.Log("get_book returned 2 members and 5 days")
	item := v.tool(t, "add_item", object{"book_id": v.book, "date": "2026-12-01", "title": "雾川"}, "")
	itemID := textField(t, item, "id")
	group := textField(t, item, "change_set_id")
	if !core.ValidID(group) {
		t.Fatal("missing change group")
	}
	wantFields(t, item, object{"title": "雾川", "version": 1})
	visible := v.call(t, v.peer, "getItem", v.book+"/"+itemID, "", 200)
	wantFields(t, visible.body, object{"id": itemID, "version": 1, "title": "雾川"})
	detail := v.call(t, v.peer, "getChangeSet", v.book+"/"+group, "", 200)
	wantFields(t, detail.body, object{"status": "applied", "op_count": 1})
	wantFields(t, obj(t, detail.body["actor"]), object{"via": "mcp", "ai_connection_id": id, "member_id": v.member})
	pre := textField(t, detail.body, "pre_snapshot_id")
	if !core.ValidID(pre) {
		t.Fatal("missing pre-change snapshot")
	}
	t.Log("add_item returned version 1 and change_set_id, second session GET item=200, actor=mcp, pre_snapshot_id present")
	v.cleanLogs(t)
}
