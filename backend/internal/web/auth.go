package web

import (
	"net/http"
	"net/url"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/clientip"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
)

const browserCookie = "tp_login"

func (a API) sessionRoutes(r *server.Routes) {
	r.Handle("GET", "/auth/login", a.limitLogin(a.browserAuth(false)))
	r.Handle("GET", "/auth/callback", a.browserAuth(true))
	r.Handle("POST", "/auth/dev-login", a.limitLogin(a.devLogin))
	r.Handle("POST", "/auth/app-sessions", a.limitLogin(a.exchangeApp))
	r.Handle("POST", "/auth/logout", a.logout)
	r.Handle("GET", "/api/v1/me", a.me)
	r.Handle("GET", "/api/v1/me/app-sessions", a.listAppSessions)
	r.Handle("DELETE", "/api/v1/me/app-sessions/{session_id}", a.revokeAppSession)
	r.HandleRaw("GET", "/.well-known/apple-app-site-association", http.HandlerFunc(a.association), server.Limits{})
}

// Allocate once per endpoint. Web and native login share the same bucket
// before any query parsing or allocation of a pending login.
func (a API) limitLogin(next server.Endpoint) server.Endpoint {
	quota := clientip.NewQuota(1, 60)
	return func(r *http.Request) (server.Result, error) {
		if !quota.Allow(a.TrustedProxies.Source(r), time.Now()) {
			return server.Result{}, &core.Error{Code: core.RateLimited}
		}
		return next(r)
	}
}

func hasSessionCookie(r *http.Request) bool {
	return len(r.CookiesNamed(session.Cookie)) != 0
}

func privateCookie(name, value, path string, maxAge int) *http.Cookie {
	if value == "" {
		maxAge = -1
	}
	return &http.Cookie{Name: name, Value: value, Path: path, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: maxAge}
}

func sessionCookie(token string) *http.Cookie {
	return privateCookie(session.Cookie, token, "/", 30*24*3600)
}

func redirect(location string, cookies ...*http.Cookie) server.Result {
	header := make(http.Header)
	header.Set("Location", location)
	header.Set("Referrer-Policy", "no-referrer")
	for _, cookie := range cookies {
		header.Add("Set-Cookie", cookie.String())
	}
	return server.Result{Status: http.StatusFound, Header: header}
}

// Both browser routes reject bearer credentials before parsing the query.
func (a API) browserAuth(callback bool) server.Endpoint {
	return func(r *http.Request) (server.Result, error) {
		if a.Development || a.Login.Store == nil {
			return server.Result{}, &core.Error{Code: core.NotFound}
		}
		if len(r.Header.Values("Authorization")) != 0 {
			return server.Result{}, &core.Error{Code: core.HumanOnly}
		}
		q, err := url.ParseQuery(r.URL.RawQuery)
		if callback {
			if err != nil {
				return server.Result{}, &core.Error{Code: core.Unauthenticated}
			}
			return a.callback(r, q)
		}
		if err != nil {
			return server.Result{}, core.Invalid("return_to")
		}
		target, browser, err := a.Login.Login(r.Context(), q)
		if err != nil {
			return server.Result{}, err
		}
		return redirect(target, privateCookie(browserCookie, browser, "/auth/callback", 600)), nil
	}
}

func (a API) callback(r *http.Request, q url.Values) (server.Result, error) {
	target, token, err := a.Login.Callback(r.Context(), q, session.CookieValue(r, browserCookie))
	if err != nil {
		return server.Result{}, err
	}
	clearLogin := privateCookie(browserCookie, "", "/auth/callback", 0)
	if token == "" {
		return redirect(target, clearLogin), nil
	}
	return redirect(target, sessionCookie(token), clearLogin), nil
}

func sessionInput(r *http.Request, policy bodyPolicy, allowKey bool) (core.Data, error) {
	keys := r.Header.Values("Idempotency-Key")
	switch {
	case len(keys) > 1 || len(keys) == 1 && (!allowKey || !keyPattern.MatchString(keys[0])):
		return nil, core.Invalid("Idempotency-Key")
	case len(r.Header.Values("X-Change-Set")) != 0:
		return nil, core.Invalid("X-Change-Set")
	case len(r.Header.Values("If-Match")) != 0:
		return nil, core.Invalid("If-Match")
	}
	input, err := readObject(r, policy)
	if err == nil && policy == optionalObject && len(input) != 0 {
		return nil, core.Invalid("body")
	}
	return input, err
}

func (a API) devLogin(r *http.Request) (server.Result, error) {
	if !a.Development || a.Login.Store == nil {
		return server.Result{}, &core.Error{Code: core.NotFound}
	}
	if len(r.Header.Values("Authorization")) != 0 {
		return server.Result{}, &core.Error{Code: core.HumanOnly}
	}
	if r.URL.RawQuery != "" {
		return server.Result{}, core.Invalid("query")
	}
	input, err := sessionInput(r, requiredObject, true)
	if err != nil {
		return server.Result{}, err
	}
	if !fields.Exact(input, "name") {
		return a.devAppLogin(r, input)
	}
	profile, err := a.Login.Provider.Identify(r.Context(), input.String("name"), "")
	if err != nil {
		return server.Result{}, err
	}
	token, err := a.Login.Store.Issue(r.Context(), profile, r.Header.Get("Idempotency-Key"), session.CookieValue(r, session.Cookie))
	if err != nil {
		return server.Result{}, diagnostic.At("identity", "issue local session", err)
	}
	return cookieResult(token), nil
}

func cookieResult(token string) server.Result {
	return server.Result{Status: http.StatusNoContent, Header: http.Header{"Set-Cookie": {sessionCookie(token).String()}}}
}

func (a API) logout(r *http.Request) (server.Result, error) {
	key := r.Header.Get("Idempotency-Key")
	if len(r.Header.Values("Authorization")) != 0 {
		raw, native, err := a.bearer(r)
		if err != nil {
			return server.Result{}, err
		}
		if !native {
			if _, err = a.Access.AuthenticateToken(r.Context(), raw); err != nil {
				return server.Result{}, err
			}
			return server.Result{}, &core.Error{Code: core.HumanOnly}
		}
		if _, err = sessionInput(r, optionalObject, true); err != nil {
			return server.Result{}, err
		}
		// The store also recognizes retries with the exact revoked token.
		err = a.apps.LogoutApp(r.Context(), raw, key)
		return server.Result{Status: http.StatusNoContent}, err
	}
	previous := session.CookieValue(r, session.Cookie)
	if previous == "" || a.Login.Store == nil {
		return server.Result{}, &core.Error{Code: core.Unauthenticated}
	}
	if _, err := sessionInput(r, optionalObject, true); err != nil {
		return server.Result{}, err
	}
	var csrf string
	if values := r.Header.Values("X-TP-CSRF"); len(values) == 1 {
		csrf = values[0]
	}
	if err := a.Login.Store.Revoke(r.Context(), previous, csrf, key); err != nil {
		return server.Result{}, diagnostic.At("identity", "log out", err)
	}
	return cookieResult(""), nil
}

func (a API) human(r *http.Request) (session.Principal, error) {
	p, err := a.principal(r)
	if err == nil && p.Actor.Via != core.Web {
		return session.Principal{}, &core.Error{Code: core.HumanOnly}
	}
	return p, err
}

func (a API) me(r *http.Request) (server.Result, error) {
	p, err := a.human(r)
	if err != nil {
		return server.Result{}, err
	}
	csrf := p.CSRF
	if p.AppSessionID != "" {
		csrf = "app" // Nonempty wire value for iOS. Never used for authentication.
	}
	return server.Result{Body: core.Data{"id": p.User.ID, "display_name": p.User.DisplayName, "avatar_url": p.User.AvatarURL, "csrf_token": csrf}}, nil
}
