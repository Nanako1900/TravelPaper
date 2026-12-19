// Package web binds authenticated HTTP requests to core commands.
package web

import (
	"crypto/hmac"
	"net/http"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
)

// API binds one server to its engine and authenticated principal lookup.
type API struct {
	Engine  *changes.Engine
	Resolve func(*http.Request) (session.Principal, error)
}

const bookPath = "/api/v1/books/{book_id}"

// Register installs the HTTP adapters. No command name comes from user input.
func (a API) Register(r *server.Routes) {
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
