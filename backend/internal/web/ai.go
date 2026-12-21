package web

import (
	"net/http"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/mcp"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

func (a API) aiRoutes(r *server.Routes) {
	transport := mcp.Handler(a.Engine, a.Access, a.OAuth.PublicURL, a.Files)
	for _, method := range []string{"GET", "POST", "DELETE"} {
		limits := server.Limits{MaxBody: mcp.BodyLimit, WriteTimeout: 2 * time.Minute}
		if method == http.MethodPost {
			limits.MaxBody, limits.StreamBody = mcp.UploadBodyLimit, true
			limits.ReadTimeout, limits.WriteTimeout = 2*time.Minute, mcp.PostWriteTimeout
		}
		r.HandleRaw(method, "/mcp", transport, limits)
	}
	auth := a.OAuth.Handler()
	for _, path := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp", "/.well-known/oauth-authorization-server", "/oauth/authorize"} {
		r.HandleRaw("GET", path, auth, server.Limits{})
	}
	for _, path := range []string{"/oauth/authorize", "/oauth/token", "/oauth/revoke", "/oauth/register"} {
		r.HandleRaw("POST", path, auth, server.Limits{})
	}
	const connections = "/api/v1/me/ai-connections"
	r.Handle("GET", connections, a.connections)
	r.Handle("PATCH", connections+"/{connection_id}", a.connections)
	r.Handle("DELETE", connections+"/{connection_id}", a.connections)
}

// Grants are account settings. They have their own version and never form
// part of a book, a snapshot or a change set.
func (a API) connections(r *http.Request) (server.Result, error) {
	p, err := a.principal(r)
	if err != nil {
		return server.Result{}, err
	}
	if p.Actor.Via != core.Web {
		return server.Result{}, &core.Error{Code: core.HumanOnly}
	}
	user := p.Actor.UserID
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		list, listErr := a.OAuth.Store.Connections(r.Context(), user)
		if listErr != nil {
			return server.Result{}, listErr
		}
		rows := make([]core.Data, len(list))
		for i, c := range list {
			rows[i] = core.Object(core.Clone[any](c))
		}
		data, listErr := page(r, rows, rowID)
		return server.Result{Body: data}, listErr
	}
	policy := requiredObject
	if r.Method == http.MethodDelete {
		policy = optionalObject
	}
	req, c, err := command(r, p.Actor, "", "connection_id", matchRequired, policy)
	if err != nil {
		return server.Result{}, err
	}
	if req.GroupID != "" {
		return server.Result{}, core.Invalid("X-Change-Set")
	}
	if r.Method == http.MethodDelete {
		if len(c.Input) != 0 {
			return server.Result{}, core.Invalid("body")
		}
		err = a.OAuth.Store.DeleteConnection(r.Context(), user, c.Target, *c.Version)
		return server.Result{Status: http.StatusNoContent}, err
	}
	if err = a.validateGrant(r, p.Actor, c.Input); err != nil {
		return server.Result{}, err
	}
	grant, err := a.OAuth.Store.PatchConnection(r.Context(), user, c.Target, *c.Version, c.Input)
	return server.Result{Body: grant}, err
}

func (a API) validateGrant(r *http.Request, actor core.Actor, d core.Data) error {
	if len(d) == 0 || !fields.Only(d, "access", "can_create_books", "hold_changes", "book_ids") {
		return core.Invalid("body")
	}
	if access, present := d["access"]; present && access != "read" && access != "write" {
		return core.Invalid("access")
	}
	for _, key := range []string{"can_create_books", "hold_changes"} {
		if value, present := d[key]; present {
			if _, ok := value.(bool); !ok {
				return core.Invalid(key)
			}
		}
	}
	if raw, present := d["book_ids"]; present {
		values, ok := raw.([]any)
		if !ok || len(values) > 100 {
			return core.Invalid("book_ids")
		}
		ids := make([]string, len(values))
		for i, value := range values {
			id, ok := value.(string)
			if !ok {
				return core.Invalid("book_ids")
			}
			ids[i] = id
		}
		if err := a.OAuth.VerifyBooks(r.Context(), actor, ids); err != nil {
			return err
		}
		d["book_ids"] = ids
	}
	return nil
}
