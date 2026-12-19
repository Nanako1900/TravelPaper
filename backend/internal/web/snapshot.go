package web

import (
	"net/http"
	"net/url"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/history"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

func (a API) snapshotRoutes(r *server.Routes) {
	const snapshots = bookPath + "/snapshots"
	const target = snapshots + "/{snapshot_id}"
	r.Handle("GET", snapshots, a.snapshotQuery(listSnapshots))
	r.Handle("POST", snapshots, a.write("createSnapshot", "", noMatch, requiredObject))
	r.Handle("POST", target+"/set-final", a.write("setFinalSnapshot", "snapshot_id", noMatch, optionalObject))
	r.Handle("POST", target+"/restore", a.write("restoreSnapshot", "snapshot_id", noMatch, optionalObject))
	r.Handle("GET", bookPath+"/compare", a.snapshotQuery(compareVersions))
	r.Handle("POST", bookPath+"/compare/restore", a.write("restoreDifference", "", matchOptional, requiredObject))
}

func (a API) snapshotQuery(fn query) server.Endpoint {
	return func(r *http.Request) (server.Result, error) {
		p, err := a.principal(r)
		if err != nil {
			return server.Result{}, err
		}
		var result server.Result
		err = a.Engine.ReadSnapshots(r.Context(), p.Actor, r.PathValue("book_id"), func(v *changes.View) error {
			data, queryErr := fn(v, r)
			result.Body = data
			return queryErr
		})
		return result, err
	}
}

func listSnapshots(v *changes.View, r *http.Request) (core.Data, error) {
	cursor, limit, err := paging(r)
	if err != nil {
		return nil, err
	}
	return history.List(v, cursor, limit)
}

func compareVersions(v *changes.View, r *http.Request) (core.Data, error) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, core.Invalid("query")
	}
	from, to, ai := q.Get("from"), q.Get("to"), q.Get("via_ai_only")
	if len(q["from"]) != 1 || !core.ValidID(from) {
		return nil, core.Invalid("from")
	}
	if q.Has("to") && (len(q["to"]) != 1 || to != "now" && !core.ValidID(to)) {
		return nil, core.Invalid("to")
	}
	if q.Has("via_ai_only") && (len(q["via_ai_only"]) != 1 || ai != "true" && ai != "false") {
		return nil, core.Invalid("via_ai_only")
	}
	return history.Compare(v, from, to, ai == "true")
}
