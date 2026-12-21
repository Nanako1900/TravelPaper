package web

import (
	"context"
	"errors"
	"net/http"

	"github.com/Nanako1900/TravelPaper/backend/internal/books"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/companions"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

const invitePath = "/api/v1/invites/{token}"

func (a API) identityRoutes(r *server.Routes) {
	r.Handle("GET", "/auth/login", a.browserAuth(false))
	r.Handle("GET", "/auth/callback", a.browserAuth(true))
	r.Handle("POST", "/auth/dev-login", a.changeSession(true))
	r.Handle("POST", "/auth/logout", a.changeSession(false))
	r.Handle("GET", "/api/v1/me", a.me)
	r.Handle("GET", "/api/v1/me/attention", a.attention)
	r.Handle("GET", "/api/v1/books", a.listBooks)
	r.Handle("POST", "/api/v1/books", a.write("createBook", "", noMatch, requiredObject))
	r.Handle("GET", bookPath, a.report(books.Overview))
	r.Handle("PATCH", bookPath, a.write("patchBook", "book_id", matchRequired, requiredObject))
	for _, op := range []struct{ path, name string }{
		{"/archive", "archiveBook"}, {"/unarchive", "unarchiveBook"},
		{"/deletion", "requestBookDeletion"}, {"/deletion/approve", "approveBookDeletion"},
	} {
		r.Handle("POST", bookPath+op.path, a.write(op.name, "book_id", matchRequired, optionalObject))
	}
	r.Handle("DELETE", bookPath+"/deletion", a.write("cancelBookDeletion", "book_id", matchOptional, optionalObject))
	const people = bookPath + "/members"
	r.Handle("GET", people, a.read(listMembers))
	r.Handle("POST", people, a.write("createMember", "", noMatch, requiredObject))
	r.Handle("POST", people+"/me/leave", a.write("leaveBook", "", matchRequired, optionalObject))
	r.Handle("POST", people+"/{member_id}/unclaim", a.write("unclaimMember", "member_id", matchRequired, optionalObject))
	const removal = people + "/{member_id}/removal"
	r.Handle("POST", removal, a.write("requestMemberRemoval", "member_id", matchRequired, optionalObject))
	r.Handle("POST", removal+"/approve", a.write("approveMemberRemoval", "member_id", matchRequired, optionalObject))
	r.Handle("DELETE", removal, a.write("cancelMemberRemoval", "member_id", matchRequired, optionalObject))
	r.Handle("GET", bookPath+"/invite", a.report(a.Invites.Invite))
	r.Handle("PUT", bookPath+"/invite", a.write("setInvite", "", noMatch, requiredObject))
	r.Handle("GET", invitePath, a.cover)
	r.Handle("POST", invitePath+"/accept", a.write("acceptInvite", "token", noMatch, optionalObject))
}

type bookReader func(context.Context, core.Actor, string, func(*changes.View) error) error
type query func(*changes.View, *http.Request) (core.Data, error)

func (a API) read(fn query) server.Endpoint { return a.query(a.Engine.Read, fn) }

func (a API) query(read bookReader, fn query) server.Endpoint {
	return func(r *http.Request) (server.Result, error) {
		p, err := a.principal(r)
		if err != nil {
			return server.Result{}, err
		}
		var result server.Result
		err = read(r.Context(), p.Actor, r.PathValue("book_id"), func(v *changes.View) error {
			data, queryErr := fn(v, r)
			result.Body = data
			return queryErr
		})
		return result, err
	}
}

func (a API) report(project func(*changes.View) (core.Data, error)) server.Endpoint {
	return a.read(func(v *changes.View, _ *http.Request) (core.Data, error) { return project(v) })
}

func (a API) detail(key string, get func(*changes.View, string) (core.Data, error)) server.Endpoint {
	return a.read(func(v *changes.View, r *http.Request) (core.Data, error) {
		return get(v, r.PathValue(key))
	})
}

func (a API) listBooks(r *http.Request) (server.Result, error) {
	p, err := a.principal(r)
	if err != nil {
		return server.Result{}, err
	}
	rows, err := books.Library(r.Context(), a.Engine, p.Actor)
	if err != nil {
		return server.Result{}, err
	}
	data, err := page(r, rows, rowID)
	return server.Result{Body: data}, err
}

func listMembers(v *changes.View, r *http.Request) (core.Data, error) {
	return page(r, v.RenderAll(members.Ordered(v, false)), rowID)
}

func (a API) cover(r *http.Request) (server.Result, error) {
	p, err := a.principal(r)
	if err != nil {
		if d, ok := errors.AsType[*core.Error](err); !ok || d.Code != core.Unauthenticated {
			return server.Result{}, err
		}
		p.Actor = core.Actor{}
	}
	cover, err := a.Engine.InviteCover(r.Context(), companions.Digest(r.PathValue("token")), p.Actor)
	if err != nil {
		return server.Result{}, err
	}
	return server.Result{Body: companions.Cover(cover)}, nil
}
