package web

import (
	"net/http"
	"net/url"
	"regexp"
	"strconv"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

var cursorPattern = regexp.MustCompile(`^[A-Za-z0-9._~-]{1,512}$`)

func paging(r *http.Request) (string, int, error) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return "", 0, core.Invalid("query")
	}
	cursor := q.Get("cursor")
	if q.Has("cursor") && (len(q["cursor"]) != 1 || !cursorPattern.MatchString(cursor)) {
		return "", 0, core.Invalid("cursor")
	}
	limit := 20
	if q.Has("limit") {
		limit, err = strconv.Atoi(q.Get("limit"))
		if err != nil || limit < 1 || limit > 100 || len(q["limit"]) != 1 || strconv.Itoa(limit) != q.Get("limit") {
			return "", 0, core.Invalid("limit")
		}
	}
	return cursor, limit, nil
}

func rowID(row core.Data) string { return row.String("id") }

// page receives already-authorized and sorted rows. Keys are stable across
// pages and never reveal an index into hidden data.
func page(r *http.Request, rows []core.Data, id func(core.Data) string) (core.Data, error) {
	cursor, limit, err := paging(r)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []core.Data{}
	}
	return core.Page(rows, cursor, limit, id)
}

// paged delegates cursor validation and slicing to the authorized view.
func paged(list func(*changes.View, string, int) (core.Data, error)) query {
	return func(v *changes.View, r *http.Request) (core.Data, error) {
		cursor, limit, err := paging(r)
		if err != nil {
			return nil, err
		}
		return list(v, cursor, limit)
	}
}

func (a API) list(rows func(*changes.View) ([]core.Data, error), key func(core.Data) string) server.Endpoint {
	return a.read(func(v *changes.View, r *http.Request) (core.Data, error) {
		data, err := rows(v)
		if err != nil {
			return nil, err
		}
		return page(r, data, key)
	})
}
