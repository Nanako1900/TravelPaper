// Package web binds authenticated HTTP requests to core commands.
package web

import (
	"crypto/hmac"
	"net/http"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/books"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/companions"
	"github.com/Nanako1900/TravelPaper/backend/internal/config"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/identity"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
)

// API binds one server to its engine and authenticated principal lookup.
type API struct {
	Engine      *changes.Engine
	Resolve     func(*http.Request) (session.Principal, error)
	Login       identity.Flow
	Development bool
	Invites     companions.Service
}

// New wires the same domain commands into the application and HTTP tests.
func New(e *changes.Engine, sessions session.Reader, cfg config.Config) API {
	var provider account.Provider = identity.Dev{}
	if cfg.AuthMode == "nanako" {
		provider = identity.NewNanako(cfg.NanakoBaseURL, cfg.NanakoClientID, cfg.NanakoClientSecret, cfg.PublicURL)
	}
	i := companions.Service{PublicURL: cfg.PublicURL, Secret: cfg.SessionSecret}
	members.Register(e)
	books.Register(e)
	i.Register(e)
	return API{Engine: e, Resolve: sessions.Resolve, Login: identity.Flow{Store: sessions, Provider: provider}, Development: cfg.AuthMode == "dev", Invites: i}
}

const bookPath = "/api/v1/books/{book_id}"

// Register installs the HTTP adapters. No command name comes from user input.
func (a API) Register(r *server.Routes) {
	a.identityRoutes(r)
	r.Handle("PATCH", bookPath+"/members/{member_id}", a.write("patchMember", "member_id", matchRequired, requiredObject))
	for _, op := range []struct{ suffix, name string }{
		{"revert", "revertChangeSet"}, {"confirm", "confirmChangeSet"}, {"discard", "discardChangeSet"},
	} {
		r.Handle("POST", bookPath+"/changes/{change_set_id}/"+op.suffix, a.write(op.name, "change_set_id", noMatch, optionalObject))
	}
}

func (a API) principal(req *http.Request) (session.Principal, error) {
	p, err := a.Resolve(req)
	if err != nil {
		return session.Principal{}, err
	}
	if !core.ValidID(p.Actor.UserID) {
		return session.Principal{}, &core.Error{Code: core.Unauthenticated}
	}
	if p.Actor.Via == core.Web {
		if raw := cookieValue(req, session.Cookie); raw != "" {
			server.SetCookie(req, sessionCookie(raw))
		}
	}
	if req.Method != "GET" && req.Method != "HEAD" && p.Actor.Via == core.Web {
		values := req.Header.Values("X-TP-CSRF")
		if len(values) != 1 || p.CSRF == "" || !hmac.Equal([]byte(values[0]), []byte(p.CSRF)) {
			return session.Principal{}, &core.Error{Code: core.Forbidden}
		}
	}
	return p, nil
}

func (a API) write(name, target string, match matchPolicy, body bodyPolicy) server.Endpoint {
	return func(r *http.Request) (server.Result, error) {
		p, err := a.principal(r)
		if err != nil {
			return server.Result{}, err
		}
		req, c, err := command(r, p.Actor, name, target, match, body)
		if err != nil {
			return server.Result{}, err
		}
		if name == "acceptInvite" {
			c.Target = companions.Digest(c.Target)
		}
		result, err := a.Engine.Execute(r.Context(), req, c)
		if err != nil {
			return server.Result{}, err
		}
		return response(result), nil
	}
}

func response(result changes.Result) server.Result {
	headers := make(http.Header)
	if result.GroupID != "" {
		headers.Set("X-Change-Set", result.GroupID)
	}
	return server.Result{Status: result.Status, Body: result.Body, Header: headers}
}
