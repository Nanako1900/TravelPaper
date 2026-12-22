package web

import (
	"errors"
	"io/fs"
	"net/http"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/publicbook"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

func (a API) shareRoutes(r *server.Routes) {
	const settings = bookPath + "/share"
	r.Handle("GET", settings, a.report(a.Shares.Settings))
	r.Handle("PUT", settings, a.write("setShare", "", matchRequired, requiredObject))
	a.publicRoutes(r, time.Now)
}

func (a API) publicRoutes(r *server.Routes, now func() time.Time) {
	// This entry point deliberately never resolves cookies or bearer grants.
	const path = "/api/v1/public/books/{token}"
	books, photos := newShareQuota(1, 60), newShareQuota(3, 180)
	r.Handle("GET", path, func(req *http.Request) (server.Result, error) {
		book, _, err := a.publicView(req, books, now())
		return server.Result{Body: book}, err
	})
	// Reproject for every photo, even on HEAD. A former URL or a known private
	// attachment ID by itself never confers access to the current object.
	resolve := func(req *http.Request) (core.Record, error) {
		_, files, err := a.publicView(req, photos, now())
		if err != nil {
			return core.Record{}, err
		}
		row, ok := files[req.PathValue("photo_id")]
		if !ok {
			return core.Record{}, &core.Error{Code: core.NotFound}
		}
		return row, nil
	}
	r.HandleRaw("GET", path+"/photos/{photo_id}", stream(resolve, a.publicPhoto), server.Limits{WriteTimeout: 2 * time.Minute})
}

func (a API) publicView(r *http.Request, quota shareQuota, now time.Time) (core.Data, map[string]core.Record, error) {
	token := r.PathValue("token")
	source := a.TrustedProxies.Source(r)
	matched := false
	admit := func() error {
		matched = true
		return quota.charge(source, true, now)
	}
	var data core.Data
	var photos map[string]core.Record
	err := a.Shares.Read(r.Context(), a.Engine, token, admit, func(live *changes.View, settings core.Data) error {
		var err error
		data, photos, err = publicbook.Project(live, settings, token)
		return diagnostic.At("sharing", "project public book", err)
	})
	if err != nil {
		// An absent final edition or photo doesn't make its link invalid.
		// Avoid charging both buckets, and never hide infrastructure errors.
		if problem, ok := errors.AsType[*core.Error](err); !matched && ok && problem.Code == core.NotFound {
			if limited := quota.charge(source, false, now); limited != nil {
				return nil, nil, limited
			}
		}
		return nil, nil, diagnostic.At("sharing", "read public book", err)
	}
	return data, photos, nil
}

func (a API) publicPhoto(w http.ResponseWriter, r *http.Request, row core.Record) error {
	if a.Files == nil {
		return diagnostic.At("sharing", "configure photos", fs.ErrInvalid)
	}
	ctx, release := attachments.WithFileResponse(r.Context())
	defer release()
	file, err := a.Files.Open(ctx, row)
	if err != nil {
		return diagnostic.At("sharing", "open public photo", err)
	}
	if file.MIME != "image/jpeg" && file.MIME != "image/png" {
		return diagnostic.At("sharing", "verify photo type", fs.ErrInvalid)
	}
	serveFile(w, r, file, false)
	return nil
}
