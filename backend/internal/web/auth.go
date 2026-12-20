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

func cookieValue(r *http.Request, name string) string {
	cookies := r.CookiesNamed(name)
	if len(cookies) != 1 || len(cookies[0].Value) > 256 {
		return ""
	}
	return cookies[0].Value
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

func (a API) login(r *http.Request) (server.Result, error) {
	if a.Development || a.Login.Store == nil {
		return server.Result{}, &core.Error{Code: core.NotFound}
	}
	if len(r.Header.Values("Authorization")) != 0 {
		return server.Result{}, &core.Error{Code: core.HumanOnly}
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || q.Has("return_to") && (q.Get("return_to") == "" || len(q["return_to"]) != 1) {
		return server.Result{}, core.Invalid("return_to")
	}
	target, browser, err := a.Login.Begin(r.Context(), q.Get("return_to"))
	if err != nil {
		return server.Result{}, err
	}
	return redirect(target, privateCookie(browserCookie, browser, "/auth/callback", 600)), nil
}

func (a API) callback(r *http.Request) (server.Result, error) {
	if a.Development || a.Login.Store == nil {
		return server.Result{}, &core.Error{Code: core.NotFound}
	}
	if len(r.Header.Values("Authorization")) != 0 {
		return server.Result{}, &core.Error{Code: core.HumanOnly}
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return server.Result{}, &core.Error{Code: core.Unauthenticated}
	}
	target, token, err := a.Login.Callback(r.Context(), q, cookieValue(r, browserCookie))
	if err != nil {
		return server.Result{}, err
	}
	clearLogin := privateCookie(browserCookie, "", "/auth/callback", 0)
	if token == "" {
		return redirect(target, clearLogin), nil
	}
	return redirect(target, sessionCookie(token), clearLogin), nil
}

func sessionRequest(r *http.Request) (string, error) {
	if len(r.Header.Values("Authorization")) != 0 {
		return "", &core.Error{Code: core.HumanOnly}
	}
	keys := r.Header.Values("Idempotency-Key")
	if len(keys) > 1 || len(keys) == 1 && !keyPattern.MatchString(keys[0]) {
		return "", core.Invalid("Idempotency-Key")
	}
	if len(r.Header.Values("X-Change-Set")) != 0 {
		return "", core.Invalid("X-Change-Set")
	}
	return r.Header.Get("Idempotency-Key"), nil
}

func completed(token string) server.Result {
	h := make(http.Header)
	h.Add("Set-Cookie", sessionCookie(token).String())
	return server.Result{Status: http.StatusNoContent, Header: h}
}

func (a API) devLogin(r *http.Request) (server.Result, error) {
	if !a.Development || a.Login.Store == nil {
		return server.Result{}, &core.Error{Code: core.NotFound}
	}
	key, err := sessionRequest(r)
	if err != nil {
		return server.Result{}, err
	}
	input, err := readObject(r, requiredObject)
	if err != nil {
		return server.Result{}, err
	}
	if len(input) != 1 {
		return server.Result{}, core.Invalid("body")
	}
	profile, err := a.Login.Provider.Identify(r.Context(), input.String("name"), "")
	if err != nil {
		return server.Result{}, err
	}
	token, err := a.Login.Store.Issue(r.Context(), profile, key, cookieValue(r, session.Cookie))
	if err != nil {
		return server.Result{}, diagnostic.At("identity", "issue local session", err)
	}
	return completed(token), nil
}

func (a API) logout(r *http.Request) (server.Result, error) {
	token := cookieValue(r, session.Cookie)
	if a.Login.Store == nil || token == "" {
		return server.Result{}, &core.Error{Code: core.Unauthenticated}
	}
	key, err := sessionRequest(r)
	if err != nil {
		return server.Result{}, err
	}
	input, err := readObject(r, optionalObject)
	if err != nil {
		return server.Result{}, err
	}
	if len(input) > 0 {
		return server.Result{}, core.Invalid("body")
	}
	var csrf string
	if len(r.Header.Values("X-TP-CSRF")) == 1 {
		csrf = r.Header.Get("X-TP-CSRF")
	}
	if err = a.Login.Store.Revoke(r.Context(), token, csrf, key); err != nil {
		return server.Result{}, diagnostic.At("identity", "log out", err)
	}
	return completed(""), nil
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
