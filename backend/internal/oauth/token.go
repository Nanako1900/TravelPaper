package oauth

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

var verifier = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)

func pkceChallenge(raw string) string {
	sum := digest(raw)
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func validChallenge(value string) bool {
	b, err := base64.RawURLEncoding.Strict().DecodeString(value)
	return len(value) == 43 && err == nil && len(b) == 32
}

func publicRequest(w http.ResponseWriter, r *http.Request) (url.Values, bool) {
	if len(r.Header.Values("Authorization")) != 0 {
		challenge := "Basic"
		if scheme, _, _ := strings.Cut(r.Header.Get("Authorization"), " "); strings.EqualFold(scheme, "Bearer") {
			challenge = "Bearer"
		}
		w.Header().Set("WWW-Authenticate", challenge)
		problem(w, http.StatusUnauthorized, invalidClient)
		return nil, false
	}
	q, ok := form(w, r, "")
	if !ok || q.Get("client_id") == "" {
		problem(w, http.StatusBadRequest, invalidRequest)
		return nil, false
	}
	if !core.ValidID(q.Get("client_id")) || q.Has("client_secret") || q.Has("client_assertion") {
		problem(w, http.StatusBadRequest, invalidClient)
		return nil, false
	}
	return q, true
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	q, ok := publicRequest(w, r)
	if !ok {
		return
	}
	if code := s.validateGrant(q); code != "" {
		problem(w, http.StatusBadRequest, code)
		return
	}
	access, refresh := core.RandomToken(), core.RandomToken()
	pair := Pair{Access: digest(access), Refresh: digest(refresh)}
	var granted string
	var err error
	if q.Get("grant_type") == "authorization_code" {
		code := Code{
			Hash: digest(q.Get("code")), ClientID: q.Get("client_id"),
			RedirectURI: q.Get("redirect_uri"), Challenge: pkceChallenge(q.Get("code_verifier")),
		}
		granted, err = s.Store.Exchange(r.Context(), code, pair)
	} else {
		granted, err = s.Store.Rotate(r.Context(), q.Get("client_id"), digest(q.Get("refresh_token")), pair)
	}
	if domain(err, core.Unauthenticated) || domain(err, core.NotFound) {
		problem(w, http.StatusBadRequest, invalidGrant)
		return
	}
	if err != nil {
		failure(w, r, "issue tokens", err)
		return
	}
	// The stored grant is authoritative. Token parameters cannot add
	// offline access or change the owner's selection of books.
	result := core.Data{
		"access_token": access, "token_type": "Bearer",
		"expires_in": int64(AccessLifetime / time.Second), "scope": granted,
	}
	if granted == offlineScope {
		result["refresh_token"] = refresh
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) validateGrant(q url.Values) string {
	if q.Get("resource") != s.PublicURL+"/mcp" {
		return "invalid_target"
	}
	if scope(q.Get("scope"), true) == "" {
		return "invalid_scope"
	}
	switch q.Get("grant_type") {
	case "":
		return invalidRequest
	case "authorization_code":
		if q.Get("code") == "" || !verifier.MatchString(q.Get("code_verifier")) || q.Has("refresh_token") {
			return invalidRequest
		}
		// OAuth 2.1 omits this field. OAuth 2.0 clients send it, in which
		// case Exchange compares it to the exact callback chosen at consent.
		if q.Has("redirect_uri") && redirectURL(q.Get("redirect_uri")) == nil {
			return invalidRequest
		}
	case "refresh_token":
		if q.Get("refresh_token") == "" || q.Has("code") || q.Has("code_verifier") || q.Has("redirect_uri") {
			return invalidRequest
		}
	default:
		return "unsupported_grant_type"
	}
	return ""
}

// RFC 7009: unknown tokens and wrong hints cannot reveal token validity.
// The store searches both token kinds and checks the client binding.
func (s *Server) revoke(w http.ResponseWriter, r *http.Request) {
	q, ok := publicRequest(w, r)
	if !ok {
		return
	}
	if q.Get("token") == "" {
		problem(w, http.StatusBadRequest, invalidRequest)
		return
	}
	err := s.Store.RevokeToken(r.Context(), q.Get("client_id"), digest(q.Get("token")))
	if err != nil && !domain(err, core.Unauthenticated) && !domain(err, core.NotFound) {
		failure(w, r, "revoke token", err)
		return
	}
	w.WriteHeader(http.StatusOK)
}
