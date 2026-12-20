package oauth

import (
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

const (
	invalidMetadata = "invalid_client_metadata"
	invalidRedirect = "invalid_redirect_uri"
)

func (h *endpoints) register(w http.ResponseWriter, r *http.Request) {
	b, ok := body(w, r, "application/json")
	if !ok || len(r.Header.Values("Authorization")) != 0 {
		problem(w, http.StatusBadRequest, invalidMetadata)
		return
	}
	d, err := fields.DecodeObject(b)
	if err != nil {
		problem(w, http.StatusBadRequest, invalidMetadata)
		return
	}
	c, code := registration(d)
	if code != "" {
		problem(w, http.StatusBadRequest, code)
		return
	}
	if !h.registrations.Allow(h.TrustedProxies.Source(r), time.Now()) {
		retryLater(w, registrationInterval)
		return
	}
	c.ID = core.NewID()
	if err = h.Store.RegisterClient(r.Context(), c); err != nil {
		if domain(err, core.RateLimited) {
			retryLater(w, time.Minute)
			return
		}
		failure(w, r, "register client", err)
		return
	}
	grants, scopes := []string{"authorization_code"}, "mcp"
	if c.Refresh {
		grants, scopes = append(grants, "refresh_token"), offlineScope
	}
	writeJSON(w, http.StatusCreated, core.Data{
		"client_id": c.ID, "client_id_issued_at": time.Now().Unix(), "client_name": c.Name,
		"redirect_uris": c.RedirectURIs, "token_endpoint_auth_method": "none",
		"response_types": []string{"code"}, "grant_types": grants, "scope": scopes,
	})
}

// Accept only public code clients. Unused metadata (e.g. logo_uri) is
// discarded, never fetched, displayed or copied to the registration.
func registration(d core.Data) (Client, string) {
	c := Client{Name: "未命名客户端"}
	if name, present := d["client_name"]; present {
		c.Name = d.String("client_name")
		if !fields.Text(name, 120) || strings.IndexFunc(c.Name, unicode.IsControl) >= 0 ||
			strings.ContainsAny(c.Name, "\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069") {
			return Client{}, invalidMetadata
		}
	}
	if method, present := d["token_endpoint_auth_method"]; present && method != "none" {
		return Client{}, invalidMetadata
	}
	if _, present := d["client_secret"]; present {
		return Client{}, invalidMetadata
	}
	if _, present := d["software_statement"]; present {
		return Client{}, "unapproved_software_statement"
	}
	if raw, present := d["response_types"]; present {
		if responses, ok := raw.([]any); !ok || len(responses) != 1 || responses[0] != "code" {
			return Client{}, invalidMetadata
		}
	}
	if raw, present := d["grant_types"]; present {
		grants, ok := raw.([]any)
		if !ok || !slices.Contains(grants, any("authorization_code")) {
			return Client{}, invalidMetadata
		}
		c.Refresh = slices.Contains(grants, any("refresh_token"))
		if len(grants) != 1 && (len(grants) != 2 || !c.Refresh) {
			return Client{}, invalidMetadata
		}
	}
	if raw, present := d["scope"]; present {
		granted := scope(d.String("scope"), c.Refresh)
		if !fields.Text(raw, 120) || granted == "" {
			return Client{}, invalidMetadata
		}
		c.Refresh = granted == offlineScope
	}
	c.RedirectURIs = redirects(d["redirect_uris"])
	if len(c.RedirectURIs) == 0 {
		return Client{}, invalidRedirect
	}
	return c, ""
}

func redirects(raw any) []string {
	list, ok := raw.([]any)
	if !ok || len(list) == 0 || len(list) > 10 {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		s, ok := item.(string)
		if !ok || redirectURL(s) == nil || slices.Contains(out, s) {
			return nil
		}
		out = append(out, s)
	}
	return out
}

var hostLabel = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func validHost(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Zone() == ""
	}
	if len(host) > 253 {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if !hostLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func loopbackIP(u *url.URL) bool {
	ip, err := netip.ParseAddr(u.Hostname())
	return u.Scheme == "http" && err == nil && ip.Zone() == "" && ip.IsLoopback()
}

func redirectURL(raw string) *url.URL {
	if !fields.URL(raw) || strings.Contains(raw, "#") || strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || !validHost(u.Hostname()) || strings.HasSuffix(u.Host, ":") {
		return nil
	}
	if u.Scheme != "https" && !loopbackIP(u) && u.Hostname() != "localhost" {
		return nil
	}
	if port := u.Port(); port != "" {
		if n, e := strconv.ParseUint(port, 10, 16); e != nil || n == 0 {
			return nil
		}
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil
	}
	for _, key := range []string{"code", "state", "iss", "error", "error_description", "error_uri", "access_token", "refresh_token"} {
		if query.Has(key) {
			return nil
		}
	}
	return u
}

// Native loopback IP callbacks may pick a fresh ephemeral port. Compare
// every other byte, including the spelling of the path and query, unchanged.
func registeredRedirect(c Client, q url.Values) string {
	if !q.Has("redirect_uri") && len(c.RedirectURIs) == 1 && redirectURL(c.RedirectURIs[0]) != nil {
		return c.RedirectURIs[0]
	}
	raw := q.Get("redirect_uri")
	u := redirectURL(raw)
	if u == nil {
		return ""
	}
	if slices.Contains(c.RedirectURIs, raw) {
		return raw
	}
	if loopbackIP(u) {
		for _, uri := range c.RedirectURIs {
			if v := redirectURL(uri); v != nil && loopbackIP(v) && withoutPort(raw, u) == withoutPort(uri, v) {
				return raw
			}
		}
	}
	return ""
}

func withoutPort(raw string, u *url.URL) string {
	return strings.Replace(raw, u.Host, strings.TrimSuffix(u.Host, ":"+u.Port()), 1)
}
