package oauth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/clientip"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
	"golang.org/x/time/rate"
)

// Server is the authorization server for this site's single MCP resource.
// PublicURL is the validated origin, never inferred from request headers.
// Session resolves the site cookie and its session-specific CSRF proof.
type Server struct {
	Store          Store
	Engine         *changes.Engine
	PublicURL      string
	Development    bool
	TrustedProxies *clientip.Proxies
	Session        func(*http.Request) (core.Actor, string, error)
}

const (
	offlineScope         = "mcp offline_access"
	invalidRequest       = "invalid_request"
	invalidGrant         = "invalid_grant"
	invalidClient        = "invalid_client"
	formType             = "application/x-www-form-urlencoded"
	maxBody              = 16 << 10
	registrationInterval = 6 * time.Second
)

type endpoints struct {
	*Server
	pending, logins               requests
	authorizations, registrations *clientip.Quota
}

// Handler constructs one handler shared across all discovery and OAuth routes.
func (s *Server) Handler() http.Handler {
	h := &endpoints{
		Server:        s,
		registrations: clientip.NewQuota(rate.Every(registrationInterval), 12),
	}
	if s.TrustedProxies == nil {
		// All visitors may share one direct peer. Keep the full login pool
		// available to that peer without trusting any forwarding headers.
		h.authorizations = clientip.NewQuota(60, 4096)
	} else {
		h.authorizations = clientip.NewQuota(1, 60)
		h.logins.perSource = 16
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/oauth-protected-resource/mcp", h.resource)
	mux.HandleFunc("GET /.well-known/oauth-protected-resource", h.resource)
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", h.metadata)
	mux.HandleFunc("GET /oauth/authorize", h.authorize)
	mux.HandleFunc("POST /oauth/authorize", h.decide)
	mux.HandleFunc("POST /oauth/register", h.register)
	mux.HandleFunc("POST /oauth/token", h.token)
	mux.HandleFunc("POST /oauth/revoke", h.revoke)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'")
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) resource(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	writeJSON(w, http.StatusOK, core.Data{
		"resource":                 s.PublicURL + "/mcp",
		"authorization_servers":    []string{s.PublicURL},
		"scopes_supported":         []string{"mcp"},
		"bearer_methods_supported": []string{"header"},
	})
}

func (s *Server) metadata(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	writeJSON(w, http.StatusOK, core.Data{
		"issuer":                                         s.PublicURL,
		"authorization_endpoint":                         s.PublicURL + "/oauth/authorize",
		"registration_endpoint":                          s.PublicURL + "/oauth/register",
		"token_endpoint":                                 s.PublicURL + "/oauth/token",
		"revocation_endpoint":                            s.PublicURL + "/oauth/revoke",
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"revocation_endpoint_auth_methods_supported":     []string{"none"},
		"code_challenge_methods_supported":               []string{"S256"},
		"authorization_response_iss_parameter_supported": true,
		"scopes_supported":                               []string{"mcp", "offline_access"},
	})
}

func writeJSON(w http.ResponseWriter, status int, body core.Data) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func problem(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, core.Data{"error": code})
}

func retryLater(w http.ResponseWriter, after time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(after/time.Second)))
	problem(w, http.StatusTooManyRequests, "temporarily_unavailable")
}

func domain(err error, code core.Code) bool {
	d, ok := errors.AsType[*core.Error](err)
	return ok && d.Code == code
}

func failure(w http.ResponseWriter, r *http.Request, step string, err error) {
	diagnostic.Failure(server.Logger(r), "handle oauth request", diagnostic.At("oauth", step, err))
	problem(w, http.StatusInternalServerError, "server_error")
}

func digest(value string) [32]byte { return sha256.Sum256([]byte(value)) }

func randomValue() string {
	var buf [32]byte
	rand.Read(buf[:])
	return base64.RawURLEncoding.EncodeToString(buf[:])
}

// Only the request body can supply token, revocation, registration or
// consent parameters. Combining a URL query with a form would be ambiguous.
func body(w http.ResponseWriter, r *http.Request, want string) ([]byte, bool) {
	if r.URL.RawQuery != "" || len(r.Header.Values("Content-Type")) != 1 {
		return nil, false
	}
	media, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != want || params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8") {
		return nil, false
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	return b, err == nil && len(b) > 0
}

func form(w http.ResponseWriter, r *http.Request, repeated string) (url.Values, bool) {
	b, ok := body(w, r, formType)
	if !ok {
		return nil, false
	}
	return parameters(string(b), repeated)
}

func parameters(raw, repeated string) (url.Values, bool) {
	if len(raw) > maxBody {
		return nil, false
	}
	q, err := url.ParseQuery(raw)
	if err != nil {
		return nil, false
	}
	for key, values := range q {
		if key == "" || key != repeated && len(values) != 1 {
			return nil, false
		}
		for _, v := range values {
			if !utf8.ValidString(v) || strings.ContainsRune(v, 0) {
				return nil, false
			}
		}
	}
	return q, true
}

func scope(raw string, refresh bool) string {
	switch raw {
	case "", "mcp":
		return "mcp"
	case offlineScope, "offline_access mcp":
		if refresh {
			return offlineScope
		}
	}
	return ""
}
