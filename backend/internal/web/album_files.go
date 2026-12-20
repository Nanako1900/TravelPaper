package web

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

func albumHeaders(h http.Header, name, typ string) {
	h.Set("Content-Type", typ)
	h.Set("Cache-Control", "private, no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	if name != "" {
		value := mime.FormatMediaType("attachment", map[string]string{"filename": name})
		if encoded, ok := strings.CutPrefix(value, "attachment; filename*=utf-8''"); ok {
			value = "attachment; filename*=UTF-8''" + encoded
		}
		h.Set("Content-Disposition", value)
	}
}

// Ignore unrecognized units, malformed ranges and multipart requests.
// Only a well-formed but unsatisfiable single range produces 416.
func fileRange(values []string, size int64) (int64, int64, int) {
	if len(values) != 1 || len(values[0]) > 128 {
		return 0, size, 200
	}
	unit, raw, ok := strings.Cut(values[0], "=")
	if !ok || !strings.EqualFold(unit, "bytes") {
		return 0, size, 200
	}
	from, to, ok := strings.Cut(raw, "-")
	if !ok || from == "" && to == "" {
		return 0, size, 200
	}
	parse := func(s string) (int64, bool) {
		var n int64
		for _, c := range s {
			if c < '0' || c > '9' {
				return 0, false
			}
			// A number longer than int64 is still a valid decimal.
			// Saturate beyond the largest supported original.
			if n < size {
				n = min(size, n*10+int64(c-'0'))
			}
		}
		return n, true
	}
	start, valid := parse(from)
	end, validEnd := parse(to)
	if !valid || !validEnd {
		return 0, size, 200
	}
	if from == "" {
		if end == 0 {
			return 0, 0, 416
		}
		return size - min(size, end), min(size, end), 206
	}
	if to != "" {
		a, b := strings.TrimLeft(from, "0"), strings.TrimLeft(to, "0")
		if len(b) < len(a) || len(a) == len(b) && b < a {
			return 0, size, 200
		}
	}
	if start >= size {
		return 0, 0, 416
	}
	if to == "" {
		end = size - 1
	}
	return start, min(end, size-1) - start + 1, 206
}

func (g gallery) file(w http.ResponseWriter, r *http.Request) {
	q, err := g.scope(r)
	if err != nil {
		server.WriteError(w, r, err)
		return
	}
	p, err := g.service.Album.Get(r.Context(), q, r.PathValue("id"))
	if err != nil {
		server.WriteError(w, r, err)
		return
	}
	part := path.Base(r.Pattern)
	if p.State != "ready" || part != album.Original && p.Preview != "ready" {
		server.WriteError(w, r, &core.Error{Code: core.NotFound})
		return
	}
	if part == album.Original {
		g.original(w, r, p)
		return
	}
	etag := `"` + p.ID + "-" + part + `"`
	for _, line := range r.Header.Values("If-None-Match") {
		for candidate := range strings.SplitSeq(line, ",") {
			tag := strings.TrimPrefix(strings.TrimSpace(candidate), "W/")
			if tag == etag || tag == "*" {
				previewHeaders(w.Header(), etag)
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}
	}
	f, err := g.service.Album.Files.OpenAlbum(r.Context(), p.Key(part), 0, -1)
	if err != nil {
		server.WriteError(w, r, err)
		return
	}
	defer func() { _ = f.Close() }()
	previewHeaders(w.Header(), etag)
	w.WriteHeader(200)
	if r.Method != "HEAD" {
		if _, err = io.Copy(w, io.LimitReader(f, album.PreviewLimit)); err != nil {
			panic(http.ErrAbortHandler)
		}
	}
}

func previewHeaders(h http.Header, etag string) {
	albumHeaders(h, "", "image/jpeg")
	h.Set("Cache-Control", "private, max-age=31536000, immutable")
	// Keep a fresh private response from being reused after a browser
	// changes accounts or sends a Bearer token for the same URL.
	h.Set("Vary", "Cookie, Authorization")
	h.Set("ETag", etag)
}

func (g gallery) original(w http.ResponseWriter, r *http.Request, p album.Photo) {
	values := r.Header.Values("Range")
	off, n, status := fileRange(values, p.Size)
	if status == 416 {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", p.Size))
		w.WriteHeader(416)
		return
	}
	length := int64(-1)
	if status == 206 {
		length = n
	}
	if r.Method != "HEAD" {
		f, err := g.service.Album.Files.OpenAlbum(r.Context(), p.Key(album.Original), off, length)
		if err != nil {
			server.WriteError(w, r, err)
			return
		}
		defer func() { _ = f.Close() }()
		serveOriginal(w, r, p, f, status, off, n)
		return
	}
	serveOriginal(w, r, p, nil, status, off, n)
}

func serveOriginal(w http.ResponseWriter, r *http.Request, p album.Photo, f io.Reader, status int, off, n int64) {
	h := w.Header()
	albumHeaders(h, p.Filename, "application/octet-stream")
	h.Set("Accept-Ranges", "bytes")
	h.Set("Content-Length", strconv.FormatInt(n, 10))
	if status == 206 {
		h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", off, off+n-1, p.Size))
	}
	w.WriteHeader(status)
	if f != nil && album.Stream(r.Context(), w, f, n) != nil {
		panic(http.ErrAbortHandler)
	}
}

func (g gallery) createDownload(r *http.Request, q album.Scope) (server.Result, error) {
	in, err := readObject(r, requiredObject)
	if err != nil {
		return server.Result{}, err
	}
	values, _ := in["ids"].([]any)
	if !fields.Only(in, "ids") || len(values) < 1 || len(values) > 10000 || r.URL.RawQuery != "" {
		return server.Result{}, core.Invalid("ids")
	}
	ids := make([]string, len(values))
	for i, v := range values {
		ids[i], _ = v.(string)
	}
	result, err := g.service.Album.CreateDownload(r.Context(), q, ids)
	return server.Result{Status: 201, Body: result}, err
}

func (g gallery) download(w http.ResponseWriter, r *http.Request) {
	q, err := g.scope(r)
	if err != nil {
		server.WriteError(w, r, err)
		return
	}
	f, err := albumFilter(r, false)
	f.Head = r.Method == "HEAD"
	if err != nil {
		server.WriteError(w, r, err)
		return
	}
	s := g.service.Album
	started := false
	ctx, cancel := context.WithTimeout(r.Context(), maxZIPDuration)
	defer cancel()
	err = s.Download(ctx, q, f, func(ctx context.Context, rows []album.Photo, start string) error {
		albumHeaders(w.Header(), "album.zip", "application/zip")
		started = true
		w.WriteHeader(200)
		if r.Method == "HEAD" {
			return nil
		}
		return s.Zip(ctx, zipResponse{ctx, w, http.NewResponseController(w)}, rows, start)
	})
	if err != nil {
		if started {
			panic(http.ErrAbortHandler)
		}
		server.WriteError(w, r, err)
	}
}
