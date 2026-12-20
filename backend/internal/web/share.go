package web

import (
	"errors"
	"io/fs"
	"net/http"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/publicbook"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

func (a API) shareRoutes(r *server.Routes) {
	const settings = bookPath + "/share"
	r.Handle("GET", settings, a.read(func(v *changes.View, _ *http.Request) (core.Data, error) { return a.Shares.Settings(v) }))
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
	r.HandleRaw("GET", path+"/photos/{photo_id}", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		a.publicPhoto(w, req, photos, now())
	}), server.Limits{WriteTimeout: 2 * time.Minute})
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

// Reproject for every photo, even on HEAD. A former URL or a known private
// attachment ID by itself never confers access to the current object.
func (a API) publicPhoto(w http.ResponseWriter, r *http.Request, quota shareQuota, now time.Time) {
	_, photos, err := a.publicView(r, quota, now)
	if err != nil {
		server.WriteError(w, r, err)
		return
	}
	row, ok := photos[r.PathValue("photo_id")]
	if !ok {
		server.WriteError(w, r, &core.Error{Code: core.NotFound})
		return
	}
	if a.Files == nil {
		server.WriteError(w, r, diagnostic.At("sharing", "configure photos", fs.ErrInvalid))
		return
	}
	file, err := a.Files.Open(r.Context(), row)
	if err != nil {
		server.WriteError(w, r, diagnostic.At("sharing", "open public photo", err))
		return
	}
	if file.MIME != "image/jpeg" && file.MIME != "image/png" {
		server.WriteError(w, r, diagnostic.At("sharing", "verify photo type", fs.ErrInvalid))
		return
	}
	serveFile(w, r, file, false)
}
