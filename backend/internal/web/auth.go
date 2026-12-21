package web

import (
	"net/http"
	"net/url"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
)

const browserCookie = "tp_login"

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
		if err != nil || q.Has("return_to") && (q.Get("return_to") == "" || len(q["return_to"]) != 1) {
			return server.Result{}, core.Invalid("return_to")
		}
		target, browser, err := a.Login.Begin(r.Context(), q.Get("return_to"))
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

func (a API) changeSession(login bool) server.Endpoint {
	return func(r *http.Request) (server.Result, error) {
		previous := session.CookieValue(r, session.Cookie)
		keys := r.Header.Values("Idempotency-Key")
		switch {
		case login && (!a.Development || a.Login.Store == nil):
			return server.Result{}, &core.Error{Code: core.NotFound}
		case !login && (previous == "" || a.Login.Store == nil):
			return server.Result{}, &core.Error{Code: core.Unauthenticated}
		case len(r.Header.Values("Authorization")) != 0:
			return server.Result{}, &core.Error{Code: core.HumanOnly}
		case len(keys) > 1 || len(keys) == 1 && !keyPattern.MatchString(keys[0]):
			return server.Result{}, core.Invalid("Idempotency-Key")
		case len(r.Header.Values("X-Change-Set")) != 0:
			return server.Result{}, core.Invalid("X-Change-Set")
		}
		policy, size := optionalObject, 0
		if login {
			policy, size = requiredObject, 1
		}
		input, err := readObject(r, policy)
		if err != nil {
			return server.Result{}, err
		}
		if len(input) != size {
			return server.Result{}, core.Invalid("body")
		}
		key := r.Header.Get("Idempotency-Key")
		var token string
		if login {
			profile, identifyErr := a.Login.Provider.Identify(r.Context(), input.String("name"), "")
			if identifyErr != nil {
				return server.Result{}, identifyErr
			}
			token, err = a.Login.Store.Issue(r.Context(), profile, key, previous)
			if err != nil {
				return server.Result{}, diagnostic.At("identity", "issue local session", err)
			}
		} else {
			var csrf string
			if values := r.Header.Values("X-TP-CSRF"); len(values) == 1 {
				csrf = values[0]
			}
			if err = a.Login.Store.Revoke(r.Context(), previous, csrf, key); err != nil {
				return server.Result{}, diagnostic.At("identity", "log out", err)
			}
		}
		return server.Result{Status: http.StatusNoContent, Header: http.Header{"Set-Cookie": {sessionCookie(token).String()}}}, nil
	}
}

func (a API) me(r *http.Request) (server.Result, error) {
	p, err := a.principal(r)
	if err != nil {
		return server.Result{}, err
	}
	if p.Actor.Via != core.Web {
		return server.Result{}, &core.Error{Code: core.HumanOnly}
	}
	return server.Result{Body: core.Data{"id": p.User.ID, "display_name": p.User.DisplayName, "avatar_url": p.User.AvatarURL, "csrf_token": p.CSRF}}, nil
}
