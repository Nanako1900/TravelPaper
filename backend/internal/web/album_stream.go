package web

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

const (
	transferIdle   = 60 * time.Second
	maxZIPDuration = 6 * time.Hour
)

func transferDeadline(end time.Time) time.Time {
	deadline := time.Now().Add(transferIdle)
	if !end.IsZero() && end.Before(deadline) {
		return end
	}
	return deadline
}

// Renew the idle deadline before each blocking operation without
// extending the absolute deadline, even on a slowly moving connection.
type albumBody struct {
	io.ReadCloser
	control *http.ResponseController
	end     time.Time
}

func (b *albumBody) Read(p []byte) (int, error) {
	if e := b.control.SetReadDeadline(transferDeadline(b.end)); e != nil && !errors.Is(e, http.ErrNotSupported) {
		return 0, e
	}
	return b.ReadCloser.Read(p)
}

// Check membership before inspecting any stream request, even for HEAD.
func (g gallery) stream(fn func(http.ResponseWriter, *http.Request, album.Scope) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q, err := g.scope(r)
		if err == nil {
			err = fn(w, r, q)
		}
		if err != nil {
			server.WriteError(w, r, err)
		}
	}
}

func (g gallery) transfer(w http.ResponseWriter, r *http.Request, q album.Scope) error {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || len(r.Header.Values("Content-Type")) != 1 || r.Header.Get("Content-Encoding") != "" {
		return core.Invalid("Content-Type")
	}
	s, id := g.service.Album, r.PathValue("id")
	body := &albumBody{ReadCloser: r.Body, control: http.NewResponseController(w), end: time.Now().Add(15 * time.Minute)}
	switch {
	case r.Pattern == albumPhoto+"/content" && media == "application/octet-stream":
		err = s.Upload(r.Context(), q, id, body)
	case r.Pattern == albumPhoto+"/preview" && media == "image/jpeg":
		err = s.ClientPreview(r.Context(), q, id, body)
	default:
		return core.Invalid("Content-Type")
	}
	if errors.Is(err, album.ErrMismatch) {
		return &core.Error{Code: "checksum_mismatch"}
	}
	if err == nil {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	}
	return err
}

type zipResponse struct {
	ctx     context.Context
	w       http.ResponseWriter
	control *http.ResponseController
}

func (z zipResponse) Write(p []byte) (int, error) {
	if e := z.ctx.Err(); e != nil {
		return 0, e
	}
	end, _ := z.ctx.Deadline()
	if e := z.control.SetWriteDeadline(transferDeadline(end)); e != nil && !errors.Is(e, http.ErrNotSupported) {
		return 0, e
	}
	return z.w.Write(p)
}
