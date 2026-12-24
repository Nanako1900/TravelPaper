// Package web binds authenticated HTTP requests to core commands.
package web

import (
	"context"
	"crypto/hmac"
	"net/http"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/book"
	"github.com/Nanako1900/TravelPaper/backend/internal/books"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/clientip"
	"github.com/Nanako1900/TravelPaper/backend/internal/companions"
	"github.com/Nanako1900/TravelPaper/backend/internal/config"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/feedback"
	"github.com/Nanako1900/TravelPaper/backend/internal/history"
	"github.com/Nanako1900/TravelPaper/backend/internal/identity"
	"github.com/Nanako1900/TravelPaper/backend/internal/mcp"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
	"github.com/Nanako1900/TravelPaper/backend/internal/oauth"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
	"github.com/Nanako1900/TravelPaper/backend/internal/sharing"
)

// BookFiles opens a file reference only after the book projection has
// authorized it. It never accepts an object key supplied by a caller.
type BookFiles interface {
	attachments.Transfer
	Open(context.Context, core.Record) (object.File, error)
}

// API binds one server to its engine and authenticated principal lookup.
type API struct {
	Feedback                feedback.Service
	owners                  map[string]bool
	readDigest, writeDigest string
	Engine                  *changes.Engine
	Files                   BookFiles
	Resolve                 func(*http.Request) (session.Principal, error)
	Login                   identity.Flow
	Development             bool
	TrustedProxies          *clientip.Proxies
	Invites                 companions.Service
	Shares                  sharing.Service
	Access                  *mcp.Access
	OAuth                   *oauth.Server
	apps                    appStore
	associationID           string
}

// New wires the same domain commands into the application and HTTP tests.
func New(e *changes.Engine, sessions session.Reader, cfg config.Config) API {
	var provider account.Provider = identity.Dev{}
	if cfg.AuthMode == "nanako" {
		provider = identity.NewNanako(cfg.NanakoBaseURL, cfg.NanakoClientID, cfg.NanakoClientSecret, cfg.PublicURL)
	}
	i := companions.Service{PublicURL: cfg.PublicURL, Secret: cfg.SessionSecret}
	links := sharing.Service{PublicURL: cfg.PublicURL, Secret: cfg.SessionSecret}
	members.Register(e)
	books.Register(e)
	i.Register(e)
	registerItinerary(e)
	registerLedger(e)
	attachments.Register(e)
	book.Register(e)
	links.Register(e)
	history.Register(e)
	grant := &oauth.Server{Store: sessions, Engine: e, PublicURL: cfg.PublicURL, Development: cfg.AuthMode == "dev",
		TrustedProxies: cfg.TrustedProxies,
		Session: func(r *http.Request) (core.Actor, string, error) {
			p, err := sessions.Resolve(r)
			if err == nil && p.Actor.Via == core.Web {
				renewSession(r)
			}
			return p.Actor, p.CSRF, err
		},
	}
	api := API{
		Engine: e, Access: mcp.NewAccess(sessions), OAuth: grant, Resolve: sessions.Resolve,
		Login: identity.Flow{Store: sessions, Provider: provider}, Development: cfg.AuthMode == "dev",
		Invites: i, Shares: links, TrustedProxies: cfg.TrustedProxies,
	}
	if cfg.Feedback != nil {
		api.owners = cfg.Feedback.Owners
		api.readDigest, api.writeDigest = cfg.Feedback.ReadDigest, cfg.Feedback.WriteDigest
	}
	if cfg.App != nil {
		api.associationID = cfg.App.AssociationID
		if len(cfg.App.Redirects) > 0 {
			api.apps, api.Login.AppCodes = sessions, sessions
			api.Login.AppRedirects = cfg.App.Redirects
		}
	}
	return api
}

// stream resolves the route's own credentials before parsing its body or
// opening a file. Once output starts, handlers must abort on stream errors.
func stream[T any](resolve func(*http.Request) (T, error), send func(http.ResponseWriter, *http.Request, T) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, err := resolve(r)
		if err == nil {
			err = send(w, r, scope)
		}
		if err != nil {
			server.WriteError(w, r, err)
		}
	}
}

const bookPath = "/api/v1/books/{book_id}"

// Register installs the HTTP adapters. No command name comes from user input.
func (a API) Register(r *server.Routes) {
	a.identityRoutes(r)
	a.feedbackRoutes(r)
	a.queueRoutes(r)
	r.Handle("PATCH", bookPath+"/members/{member_id}", a.write("patchMember", "member_id", matchRequired, requiredObject))
	a.historyRoutes(r)
	a.itineraryRoutes(r)
	a.ledgerRoutes(r)
	a.snapshotRoutes(r)
	a.attachmentRoutes(r)
	a.albumRoutes(r)
	a.pageRoutes(r)
	a.shareRoutes(r)
	a.exportRoutes(r)
	if a.OAuth != nil {
		a.aiRoutes(r)
	}
}

// bearer selects one credential store. Logout also uses this decision before
// looking up a revoked token's retry proof.
func (a API) bearer(req *http.Request) (token string, native bool, err error) {
	token, ok := account.Bearer(req)
	if !ok {
		return "", false, &core.Error{Code: core.Unauthenticated}
	}
	native = strings.HasPrefix(token, account.AppTokenPrefix)
	if native && (a.apps == nil || hasSessionCookie(req)) || !native && a.Access == nil {
		return "", false, &core.Error{Code: core.Unauthenticated}
	}
	return token, native, nil
}

func (a API) principal(req *http.Request) (session.Principal, error) {
	if len(req.Header.Values("Authorization")) != 0 {
		token, native, err := a.bearer(req)
		if err != nil {
			return session.Principal{}, err
		}
		if native {
			return a.apps.ResolveApp(req.Context(), token)
		}
		actor, err := a.Access.AuthenticateToken(req.Context(), token)
		return session.Principal{Actor: actor}, err
	}
	p, err := a.Resolve(req)
	if err != nil {
		return session.Principal{}, err
	}
	if !core.ValidID(p.Actor.UserID) {
		return session.Principal{}, &core.Error{Code: core.Unauthenticated}
	}
	if p.Actor.Via == core.Web {
		renewSession(req)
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

func renewSession(req *http.Request) {
	if raw := session.CookieValue(req, session.Cookie); raw != "" {
		server.SetCookie(req, sessionCookie(raw))
	}
}
