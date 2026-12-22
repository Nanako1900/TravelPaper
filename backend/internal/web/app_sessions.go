package web

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"strings"
	"unicode"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/pkce"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
)

type appStore interface {
	ExchangeApp(context.Context, account.AppExchange) (string, error)
	IssueDevApp(context.Context, account.Profile, string) (string, error)
	ResolveApp(context.Context, string) (session.Principal, error)
	LogoutApp(context.Context, string, string) error
	AppSessions(context.Context, string) ([]account.AppSession, error)
	RevokeApp(context.Context, string, string) error
}

func validDevice(s string) bool {
	return fields.Text(s, 64) && !strings.ContainsFunc(s, func(r rune) bool {
		return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp)
	})
}

func (a API) devAppLogin(r *http.Request, input core.Data) (server.Result, error) {
	if !fields.Exact(input, "name", "client", "device_name") || input.String("client") != "ios" {
		return server.Result{}, core.Invalid("body")
	}
	if a.apps == nil {
		return server.Result{}, &core.Error{Code: core.NotFound}
	}
	if hasSessionCookie(r) || len(r.Header.Values("Idempotency-Key")) != 0 {
		return server.Result{}, core.Invalid("request")
	}
	device := input.String("device_name")
	if !validDevice(device) {
		return server.Result{}, core.Invalid("device_name")
	}
	profile, err := a.Login.Provider.Identify(r.Context(), input.String("name"), "")
	if err != nil {
		return server.Result{}, err
	}
	token, err := a.apps.IssueDevApp(r.Context(), profile, device)
	return appResult(token, err)
}

func appResult(token string, err error) (server.Result, error) {
	if err != nil {
		return server.Result{}, err
	}
	return server.Result{Body: core.Data{"token": token}}, nil
}

func (a API) exchangeApp(r *http.Request) (server.Result, error) {
	if a.apps == nil {
		return server.Result{}, &core.Error{Code: core.NotFound}
	}
	if r.URL.RawQuery != "" || hasSessionCookie(r) || len(r.Header.Values("Authorization")) != 0 {
		return server.Result{}, core.Invalid("request")
	}
	input, err := sessionInput(r, requiredObject, false)
	if err != nil {
		return server.Result{}, err
	}
	if !fields.Only(input, "client", "code", "code_verifier", "device_name") {
		return server.Result{}, core.Invalid("body")
	}
	device := input.String("device_name")
	if !validDevice(device) {
		return server.Result{}, core.Invalid("device_name")
	}
	client, code, verifier := input.String("client"), input.String("code"), input.String("code_verifier")
	if client != "ios" || !pkce.ValidChallenge(code) || !pkce.ValidVerifier(verifier) {
		return server.Result{}, &core.Error{Code: core.Unauthenticated}
	}
	return appResult(a.apps.ExchangeApp(r.Context(), account.AppExchange{
		CodeHash: sha256.Sum256([]byte(code)), Client: client, Challenge: pkce.Challenge(verifier),
		DeviceName: device, Redirects: a.Login.AppRedirects,
	}))
}

func (a API) listAppSessions(r *http.Request) (server.Result, error) {
	if a.apps == nil {
		return server.Result{}, &core.Error{Code: core.NotFound}
	}
	p, err := a.human(r)
	if err != nil {
		return server.Result{}, err
	}
	devices, err := a.apps.AppSessions(r.Context(), p.User.ID)
	if err != nil {
		return server.Result{}, err
	}
	rows := make([]core.Data, len(devices))
	for i, d := range devices {
		rows[i] = core.Data{
			"id": d.ID, "client": d.Client, "device_name": d.DeviceName,
			"created_at": d.CreatedAt, "last_used_at": d.LastUsedAt, "expires_at": d.ExpiresAt,
			"current": d.ID == p.AppSessionID,
		}
	}
	data, err := page(r, rows, rowID)
	return server.Result{Body: data}, err
}

func (a API) revokeAppSession(r *http.Request) (server.Result, error) {
	if a.apps == nil {
		return server.Result{}, &core.Error{Code: core.NotFound}
	}
	p, err := a.human(r)
	if err != nil {
		return server.Result{}, err
	}
	if _, err = sessionInput(r, optionalObject, false); err != nil {
		return server.Result{}, err
	}
	err = a.apps.RevokeApp(r.Context(), p.User.ID, r.PathValue("session_id"))
	return server.Result{Status: http.StatusNoContent}, err
}

// association is public and cacheable. It never reads or renews credentials.
func (a API) association(w http.ResponseWriter, r *http.Request) {
	if a.associationID == "" {
		server.WriteError(w, r, &core.Error{Code: core.NotFound})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	if r.Method != http.MethodHead {
		_ = json.NewEncoder(w).Encode(core.Data{"applinks": core.Data{"details": []core.Data{{
			"appIDs": []string{a.associationID}, "components": []core.Data{{"/": "/join/*"}},
		}}}})
	}
}
