package attachments

import (
	"context"
	"sync"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Each ordinary read retains a packed object (at most 29 MiB) while
// the response drains. An archive holds a book image and manifests but
// opens only one object at a time, so give it a separate, smaller pool.
var (
	fileReads = make(chan struct{}, 4)
	archives  = make(chan struct{}, 1)
)

type responseKey struct{}

type responseReads struct {
	mu      sync.Mutex
	archive bool
	count   int
	closed  bool
}

// WithFileResponse holds each authorized read until the HTTP response is
// complete. One MCP request may have several concurrent tools returning
// slices of different packed files. The returned function must be deferred.
func WithFileResponse(ctx context.Context) (context.Context, func()) {
	r := &responseReads{}
	return context.WithValue(ctx, responseKey{}, r), r.finish
}

// WithArchive reserves the entire export, including loading the history.
// Never compete for file slots halfway through an already started ZIP.
func WithArchive(ctx context.Context) (context.Context, func(), error) {
	select {
	case archives <- struct{}{}:
		r := &responseReads{archive: true}
		return context.WithValue(ctx, responseKey{}, r), r.finish, nil
	default:
		return ctx, nil, core.ErrFileBusy
	}
}

func (r *responseReads) finish() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	r.closed = true
	if r.archive {
		<-archives
	}
	for range r.count {
		<-fileReads
	}
}

func acquireFile(ctx context.Context) (func(), error) {
	r, _ := ctx.Value(responseKey{}).(*responseReads)
	if r != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.closed {
			return nil, context.Canceled
		}
		if r.archive {
			return func() {}, nil
		}
	}
	select {
	case fileReads <- struct{}{}:
		if r == nil {
			return func() { <-fileReads }, nil
		}
		r.count++
		return func() {}, nil
	default:
		return nil, core.ErrFileBusy
	}
}
