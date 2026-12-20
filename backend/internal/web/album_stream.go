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

const transferIdle = 60 * time.Second

// Renew the deadline immediately before each blocking operation. Uploads
// also retain their absolute deadline. A ZIP may run for hours if it moves.
type albumBody struct {
	io.ReadCloser
	control *http.ResponseController
	end     time.Time
}

func (b *albumBody) Read(p []byte) (int, error) {
	deadline := time.Now().Add(transferIdle)
	if deadline.After(b.end) {
		deadline = b.end
	}
	if e := b.control.SetReadDeadline(deadline); e != nil && !errors.Is(e, http.ErrNotSupported) {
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
	if e := z.control.SetWriteDeadline(time.Now().Add(transferIdle)); e != nil && !errors.Is(e, http.ErrNotSupported) {
		return 0, e
	}
	return z.w.Write(p)
}
