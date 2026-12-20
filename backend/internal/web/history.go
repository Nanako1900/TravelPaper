package web

import (
	"net/http"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

func (a API) historyRoutes(r *server.Routes) {
	r.Handle("GET", bookPath+"/changes", a.query(listChanges, true))
	r.Handle("GET", bookPath+"/changes/{change_set_id}", func(r *http.Request) (server.Result, error) {
		p, err := a.principal(r)
		if err != nil {
			return server.Result{}, err
		}
		body, err := a.Engine.ReadChange(r.Context(), p.Actor, r.PathValue("book_id"), r.PathValue("change_set_id"))
		return server.Result{Body: body}, err
	})
	r.Handle("GET", bookPath+"/trash", a.query(listTrash, true))
	r.Handle("POST", bookPath+"/trash/{trash_id}/restore", a.write("restoreTrashEntry", "trash_id", noMatch, optionalObject))
	for _, op := range []struct{ suffix, name string }{
		{"revert", "revertChangeSet"}, {"confirm", "confirmChangeSet"}, {"discard", "discardChangeSet"},
	} {
		r.Handle("POST", bookPath+"/changes/{change_set_id}/"+op.suffix, a.write(op.name, "change_set_id", noMatch, optionalObject))
	}
}
func listChanges(v *changes.View, r *http.Request) (core.Data, error) {
	cursor, limit, err := paging(r)
	if err != nil {
		return nil, err
	}
	q := r.URL.Query()
	if q.Has("status") && (len(q["status"]) != 1 || q.Get("status") == "") {
		return nil, core.Invalid("status")
	}
	return v.Changes(cursor, limit, q.Get("status"))
}
func listTrash(v *changes.View, r *http.Request) (core.Data, error) {
	cursor, limit, err := paging(r)
	if err != nil {
		return nil, err
	}
	return v.Trash(cursor, limit)
}
