package identity

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

const (
	profileScope = "profile"
	maxResponse  = 64 << 10
)

// Nanako is a confidential OAuth 2.0 client. Nanako's endpoints are rooted
// directly at the configured host and are independent of OIDC discovery.
type Nanako struct {
	baseURL, clientID, secret, callback string
	client                              *http.Client
}

// NewNanako uses the same byte-for-byte callback URL in both requests.
// Credentials must never follow a redirect, even to another path on the host.
func NewNanako(baseURL, clientID, secret, publicURL string) *Nanako {
	return &Nanako{
		baseURL: baseURL, clientID: clientID, secret: secret,
		callback: publicURL + "/auth/callback",
		client: &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// Start prepares a top-level browser navigation. Only profile is needed.
func (n *Nanako) Start(state, challenge string) (string, error) {
	query := url.Values{
		"client_id": {n.clientID}, "redirect_uri": {n.callback},
		"response_type": {"code"}, "scope": {profileScope}, "state": {state},
		"code_challenge": {challenge}, "code_challenge_method": {"S256"},
	}
	location := n.baseURL + "/oauth/authorize?" + query.Encode()
	if !httpURL(location) {
		return "", diagnostic.At("identity", "build authorization URL", fs.ErrInvalid)
	}
	return location, nil
}

// Identify uses the access token only for the immediate profile lookup.
// Refresh tokens are never used and neither token reaches the session store.
func (n *Nanako) Identify(ctx context.Context, credential, verifier string) (account.Profile, error) {
	if !opaque(credential, 4096) || !opaque(verifier, 128) {
		return account.Profile{}, unauthorized()
	}
	access, err := n.exchange(ctx, credential, verifier)
	if err != nil {
		return account.Profile{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, n.baseURL+"/oauth/userinfo", nil)
	if err != nil {
		return account.Profile{}, diagnostic.At("identity", "build profile request", err)
	}
	req.Header.Set("Authorization", "Bearer "+access)
	user, err := n.request(req, "fetch profile")
	if err != nil {
		return account.Profile{}, err
	}
	return user.profile()
}

func (n *Nanako) exchange(ctx context.Context, code, verifier string) (string, error) {
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {verifier},
		"client_id": {n.clientID}, "client_secret": {n.secret}, "redirect_uri": {n.callback},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.baseURL+"/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", diagnostic.At("identity", "build exchange request", err)
	}
	req.GetBody = nil // Never replay a single-use authorization code.
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	token, err := n.request(req, "exchange authorization code")
	if err != nil {
		return "", err
	}
	access, _ := token["access_token"].(string)
	kind, _ := token["token_type"].(string)
	if !opaque(access, 4096) || !strings.EqualFold(kind, "Bearer") {
		return "", unauthorized()
	}
	// RFC 6749 §5.1 allows omission when the grant matches our request.
	if raw, present := token["scope"]; present {
		scope, ok := raw.(string)
		if !ok || !slices.Contains(strings.Split(scope, " "), profileScope) {
			return "", unauthorized()
		}
	}
	return access, nil
}

func (n *Nanako) request(req *http.Request, step string) (fields, error) {
	resp, err := n.client.Do(req)
	if err != nil {
		return nil, diagnostic.At("identity", step, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, unauthorized()
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil || len(body) > maxResponse || !utf8.Valid(body) || !json.Valid(body) {
		return nil, unauthorized()
	}
	return decodeFields(body)
}

type fields map[string]any

// Read exact, unique claim names. Struct decoding silently folds case and
// accepts duplicate claims. UseNumber preserves legacy numeric subjects.
func decodeFields(body []byte) (fields, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if delim, err := dec.Token(); err != nil || delim != json.Delim('{') {
		return nil, unauthorized()
	}
	out := fields{}
	for dec.More() {
		key, err := dec.Token()
		name, ok := key.(string)
		_, duplicate := out[name]
		if err != nil || !ok || duplicate || name == "error" {
			return nil, unauthorized()
		}
		var value any
		if err = dec.Decode(&value); err != nil {
			return nil, unauthorized()
		}
		out[name] = value
	}
	return out, nil
}

func (user fields) profile() (account.Profile, error) {
	sub, _ := user["sub"].(string)
	if n, ok := user["sub"].(json.Number); ok && !strings.ContainsAny(string(n), "-+.eE") {
		sub = string(n)
	}
	if !opaque(sub, 512) || strings.ContainsRune(sub, utf8.RuneError) {
		return account.Profile{}, unauthorized()
	}
	// Display names are optional. Never expose the upstream subject as a name.
	name, ok := user["name"].(string)
	if !ok && user["name"] != nil {
		return account.Profile{}, unauthorized()
	}
	missing := strings.TrimSpace(name) == ""
	if missing {
		name = "同行人"
	} else if !text(name, 120) {
		return account.Profile{}, unauthorized()
	}
	p := account.Profile{Provider: "nanako", Subject: sub, Name: name, NameIsFallback: missing}
	if raw, present := user["picture"]; present {
		picture, ok := raw.(string)
		if !ok || picture != "" && !httpURL(picture) {
			return account.Profile{}, unauthorized()
		}
		if picture != "" {
			p.Picture = &picture
		}
	}
	return p, nil
}
