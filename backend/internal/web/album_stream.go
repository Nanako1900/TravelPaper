package web

import (
	"context"
	"errors"
	"io"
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

func (g gallery) transfer(w http.ResponseWriter, r *http.Request) {
	q, err := g.scope(r)
	if err == nil {
		r.Body = &albumBody{ReadCloser: r.Body, control: http.NewResponseController(w), end: time.Now().Add(15 * time.Minute)}
		_, err = g.put(r, q)
	}
	if err != nil {
		if errors.Is(err, album.ErrMismatch) {
			err = &core.Error{Code: "checksum_mismatch"}
		}
		server.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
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
