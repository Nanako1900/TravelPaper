package web

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/bookexport"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

func (a API) exportRoutes(r *server.Routes) {
	r.HandleRaw("GET", bookPath+"/export", http.HandlerFunc(a.exportBook), server.Limits{WriteTimeout: 30 * time.Minute})
}

func (a API) exportBook(w http.ResponseWriter, r *http.Request) {
	p, err := a.principal(r)
	if err != nil {
		server.WriteError(w, r, err)
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	format := q.Get("format")
	if err != nil || len(q) != 1 || len(q["format"]) != 1 || (format != "markdown" && format != "archive") {
		server.WriteError(w, r, core.Invalid("format"))
		return
	}
	ctx, id := r.Context(), r.PathValue("book_id")
	out := &download{w: w}
	var text []byte
	var archive *bookexport.Archive
	if format == "markdown" {
		out.media, out.ext = "text/markdown; charset=utf-8", ".md"
		err = a.Engine.Read(ctx, p.Actor, id, func(v *changes.View) error {
			out.title = v.Book().Data.String("title")
			var cause error
			text, cause = bookexport.Markdown(v)
			return cause
		})
	} else {
		out.media, out.ext = "application/zip", ".zip"
		err = a.Engine.ReadSnapshots(ctx, p.Actor, id, func(v *changes.View) error {
			out.title = v.Book().Data.String("title")
			var cause error
			archive, cause = bookexport.Prepare(v)
			return cause
		})
	}
	if err != nil {
		server.WriteError(w, r, diagnostic.At("bookexport", "prepare "+format, err))
		return
	}
	if archive == nil {
		w.Header().Set("Content-Length", strconv.Itoa(len(text)))
	}
	if r.Method == http.MethodHead {
		out.start()
		return
	}

	// Reading a file and writing to a slow client must not hold a DB transaction.
	if archive == nil {
		_, err = out.Write(text)
	} else {
		var open func(context.Context, core.Record) (object.File, error)
		if a.Files != nil {
			open = a.Files.Open
		}
		err = archive.Write(ctx, out, open)
	}
	if err == nil {
		return
	}
	err = diagnostic.At("bookexport", "stream "+format, err)
	if !out.started {
		server.WriteError(w, r, err)
		return
	}
	diagnostic.Failure(server.Logger(r), "write response", err)
	// Do not append an error envelope or send the normal HTTP end of stream.
	panic(http.ErrAbortHandler)
}

// Delay all file headers until the first successful object lookup.
type download struct {
	w                 http.ResponseWriter
	title, media, ext string
	started           bool
}

func (d *download) start() {
	h := d.w.Header()
	h.Set("Content-Type", d.media)
	h.Set("Content-Disposition", exportDisposition(d.title, d.ext))
	h.Set("Cache-Control", "private, no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	d.started = true
	d.w.WriteHeader(http.StatusOK)
}

func (d *download) Write(b []byte) (int, error) {
	first := !d.started
	if first {
		d.start()
	}
	n, err := d.w.Write(b)
	if err == nil && n != len(b) {
		err = io.ErrShortWrite
	}
	if err == nil && first && d.ext == ".zip" {
		// The first file may be smaller than net/http's automatic write buffer.
		// Deliver it before reading the next object.
		if flush := http.NewResponseController(d.w).Flush(); !errors.Is(flush, http.ErrNotSupported) {
			err = flush
		}
	}
	return n, err
}

func exportDisposition(title, ext string) string {
	name := strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, title)
	// The title may contain 80 non-BMP characters. Keep a whole path
	// component within 255 UTF-8 bytes without splitting the last rune.
	for len(name)+len(ext) > 255 {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	name = strings.Trim(name, " .")
	if name == "" {
		name = "travelpaper"
	}
	escaped := strings.ReplaceAll(url.QueryEscape(name), "+", "%20")
	return `attachment; filename="travelpaper` + ext + `"; filename*=UTF-8''` + escaped + ext
}
