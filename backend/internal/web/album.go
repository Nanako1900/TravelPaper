package web

import (
	"crypto/sha256"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

const albumPath = bookPath + "/album"
const albumPhoto = albumPath + "/photos/{id}"

type gallery struct {
	api     API
	service *attachments.Service
}

func (a API) albumRoutes(routes *server.Routes) {
	svc, _ := a.Files.(*attachments.Service)
	g := gallery{a, svc}
	for _, path := range []string{albumPath, albumPath + "/activity", albumPath + "/photos", albumPhoto} {
		routes.Handle("GET", path, g.json(g.read))
	}
	for _, sub := range []string{"/photos", "/photos/move", "/photos/delete", "/photos/restore", "/photos/{id}/complete", "/photos/{id}/restore", "/photos/{id}/use-as-cover"} {
		routes.Handle("POST", albumPath+sub, g.json(g.edit))
	}
	routes.Handle("PATCH", albumPhoto, g.json(g.edit))
	routes.Handle("DELETE", albumPhoto, g.json(g.edit))
	stream := server.Limits{StreamBody: true, MaxBody: 1 << 60, ReadTimeout: transferIdle, WriteTimeout: 16 * time.Minute}
	routes.HandleRaw("PUT", albumPhoto+"/content", http.HandlerFunc(g.transfer), stream)
	routes.HandleRaw("PUT", albumPhoto+"/preview", http.HandlerFunc(g.transfer), stream)
	for _, part := range []string{album.Thumb, album.Preview, album.Original} {
		routes.HandleRaw("GET", albumPhoto+"/"+part, http.HandlerFunc(g.file), server.Limits{WriteTimeout: 15 * time.Minute})
	}
	routes.Handle("POST", albumPath+"/downloads", g.json(g.createDownload))
	routes.HandleRaw("GET", albumPath+"/download", http.HandlerFunc(g.download), server.Limits{WriteTimeout: transferIdle})
}

func (g gallery) scope(r *http.Request) (album.Scope, error) {
	p, err := g.api.principal(r)
	if err != nil {
		return album.Scope{}, err
	}
	if g.service == nil || g.service.Album == nil {
		return album.Scope{}, &core.Error{Code: core.Internal}
	}
	q := album.Scope{Actor: p.Actor, Book: r.PathValue("book_id")}
	if p.CSRF != "" {
		q.SessionHash = sha256.Sum256([]byte(p.CSRF))
	}
	return q, g.service.Album.Check(r.Context(), q)
}

func (g gallery) json(fn func(*http.Request, album.Scope) (server.Result, error)) server.Endpoint {
	return func(r *http.Request) (server.Result, error) {
		q, err := g.scope(r)
		if err != nil {
			return server.Result{}, err
		}
		res, err := fn(r, q)
		if errors.Is(err, album.ErrMismatch) {
			return albumError(422, "checksum_mismatch", "checksum mismatch", core.Data{}), nil
		}
		if c, ok := errors.AsType[*album.Capacity](err); ok {
			details := core.Data{"used_bytes": c.Used, "limit_bytes": c.Limit}
			if c.File {
				details = core.Data{"size": c.Used, "limit_bytes": c.Limit}
				return albumError(413, "payload_too_large", "request body too large", details), nil
			}
			return albumError(409, "album_full", "album full", details), nil
		}
		return res, err
	}
}
func albumError(status int, code, message string, d core.Data) server.Result {
	return server.Result{Status: status, Body: core.Data{"error": core.Data{"code": code, "message": message, "details": d}}}
}

func albumFilter(r *http.Request, list bool) (album.Filter, error) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	var f album.Filter
	if err != nil {
		return f, core.Invalid("query")
	}
	for k, values := range q {
		if len(values) != 1 || values[0] == "" {
			return f, core.Invalid("query")
		}
		switch k {
		case "selection":
			if list || len(q) != 1 {
				return f, core.Invalid("selection")
			}
			f.Selection = values[0]
		case "date":
			f.Date = values[0]
		case "item_id":
			f.Item = values[0]
		case "member_id":
			f.Member = values[0]
		case "cursor", "limit":
			if !list {
				return f, core.Invalid("query")
			}
		case "state":
			if !list || q.Has("deleted") {
				return f, core.Invalid("state")
			}
			switch values[0] {
			case "ready":
			case "uploading":
				f.Uploading = true
			case "deleted":
				f.Deleted = true
			default:
				return f, core.Invalid("state")
			}
		case "unsorted", "deleted", "without_item":
			if k == "deleted" && !list || values[0] != "true" && values[0] != "false" {
				return f, core.Invalid("query")
			}
			on := values[0] == "true"
			switch k {
			case "without_item":
				f.WithoutItem = on
			case "deleted":
				f.Deleted = on
			default:
				f.Unsorted = on
			}
		default:
			return f, core.Invalid("query")
		}
	}
	if list {
		f.Cursor, f.Limit, err = paging(r)
	}
	return f, err
}

func (g gallery) read(r *http.Request, q album.Scope) (res server.Result, err error) {
	s := g.service.Album
	switch r.Pattern {
	case albumPath:
		res.Body, err = s.Overview(r.Context(), q)
	case albumPhoto:
		res.Body, err = s.Get(r.Context(), q, r.PathValue("id"))
	case albumPath + "/activity":
		cursor, limit, e := paging(r)
		if e != nil {
			return res, e
		}
		rows, e := s.Activity(r.Context(), q, cursor, limit)
		if e != nil {
			return res, e
		}
		var next any
		if len(rows) > limit {
			rows = rows[:limit]
			next = album.ActivityCursor(rows[limit-1])
		}
		res.Body = core.Data{"items": rows, "next_cursor": next}
	default:
		f, e := albumFilter(r, true)
		if e != nil {
			return res, e
		}
		rows, e := s.List(r.Context(), q, f)
		if e != nil {
			return res, e
		}
		res.Body = album.Page(rows, f.Limit, false)
	}
	return
}

func (g gallery) put(r *http.Request, q album.Scope) (server.Result, error) {
	s, id := g.service.Album, r.PathValue("id")
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || len(r.Header.Values("Content-Type")) != 1 || r.Header.Get("Content-Encoding") != "" {
		return server.Result{}, core.Invalid("Content-Type")
	}
	switch {
	case r.Pattern == albumPhoto+"/content" && media == "application/octet-stream":
		err = s.Upload(r.Context(), q, id, r.Body)
	case r.Pattern == albumPhoto+"/preview" && media == "image/jpeg":
		err = s.ClientPreview(r.Context(), q, id, r.Body)
	default:
		return server.Result{}, core.Invalid("Content-Type")
	}
	return server.Result{Status: 204}, err
}

func (g gallery) edit(r *http.Request, q album.Scope) (res server.Result, err error) {
	s, id := g.service.Album, r.PathValue("id")
	body := requiredObject
	if r.Method == "DELETE" || r.Pattern == albumPhoto+"/complete" || r.Pattern == albumPhoto+"/restore" {
		body = optionalObject
	}
	in, e := readObject(r, body)
	if e != nil {
		return res, e
	}
	if body == optionalObject && len(in) > 0 {
		return res, core.Invalid("body")
	}
	switch r.Pattern {
	case albumPath + "/photos":
		var created bool
		res.Body, created, err = s.Register(r.Context(), q, in)
		if created {
			res.Status = 201
		}
	case albumPhoto + "/complete":
		res.Body, err = s.Complete(r.Context(), q, id)
	case albumPath + "/photos/move":
		return g.batch(r, q, in, "move")
	case albumPath + "/photos/delete":
		return g.batch(r, q, in, "delete")
	case albumPath + "/photos/restore":
		return g.batch(r, q, in, "restore")
	case albumPhoto + "/use-as-cover":
		req, c, e := commandHeaders(r, q.Actor, "useAlbumPhoto", "id", matchRequired)
		if e != nil {
			return res, e
		}
		if !fields.Only(in, "target") || core.Object(in["target"]) == nil {
			return res, core.Invalid("target")
		}
		var result changes.Result
		result, err = g.service.UseAlbumPhoto(r.Context(), req, id, core.Object(in["target"]), *c.Version)
		res = response(result)
	default:
		v, e := parseVersion(r.Header.Values("If-Match"), matchRequired)
		if e != nil {
			return res, e
		}
		action := map[string]string{"POST": "restore", "DELETE": "deleteOne", "PATCH": "move"}[r.Method]
		result, e := s.Edit(r.Context(), q, []album.Edit{{ID: id, Version: *v}}, in, action)
		if e != nil {
			return res, e
		}
		if len(result) == 0 {
			return server.Result{Status: 204}, nil
		}
		res.Body = result[0]
	}
	return
}

func (g gallery) batch(r *http.Request, q album.Scope, in core.Data, action string) (server.Result, error) {
	list, _ := in["photos"].([]any)
	_, hasDestination := in["destination"]
	if hasDestination != (action == "move") || !fields.Only(in, "photos", "destination") || len(list) < 1 || len(list) > 200 {
		return server.Result{}, core.Invalid("photos")
	}
	edits := make([]album.Edit, len(list))
	for i, v := range list {
		row := core.Object(v)
		n, ok := core.Int64(row["version"])
		if !fields.Only(row, "id", "version") || !ok || n < 1 {
			return server.Result{}, core.Invalid("photos")
		}
		edits[i] = album.Edit{ID: row.String("id"), Version: n}
	}
	result, err := g.service.Album.Edit(r.Context(), q, edits, core.Object(in["destination"]), action)
	return server.Result{Body: core.Data{"items": result}}, err
}
