// Package object defines private attachment storage. Keys are random
// identifiers. Only a book transaction can attach an object to a record.
package object

import (
	"context"
	"time"
)

const (
	// MaxFileBytes applies to both the incoming and sanitized file.
	MaxFileBytes = 20 << 20
	// MaxPreviewBytes bounds the complete set of JPEG previews.
	MaxPreviewBytes = 8 << 20
	// MaxPages bounds PDF work and the number of image blocks.
	MaxPages = 24
	// MaxObjectBytes includes the thumbnail and framing.
	MaxObjectBytes = MaxFileBytes + MaxPreviewBytes + (1 << 20)
)

// Store addresses one immutable object by canonical UUIDv7. A missing
// object returns an error matching fs.ErrNotExist. Delete is idempotent.
type Store interface {
	Put(ctx context.Context, key string, data []byte) error
	Get(ctx context.Context, key string) ([]byte, error)
	Delete(ctx context.Context, key string) error
}

// Registry tracks objects independently of book lifetime. An upload starts
// with a durable reservation. Saving a live or pending attachment adopts it
// in the book transaction. Finish reclaims any unadopted reservation.
// Sweep retries incomplete deletions and reclaims abandoned uploads.
type Registry interface {
	Stage(ctx context.Context, bookID, key, digest string, now time.Time) error
	Finish(ctx context.Context, key string, remove func(context.Context, string) error) error
	Sweep(ctx context.Context, now time.Time, remove func(context.Context, string) error) (int64, error)
}

// File contains sanitized bytes and a small preview for each page. Previews
// and the first-page thumbnail are always JPEG, including for a PDF.
type File struct {
	MIME    string
	Content []byte
	Thumb   []byte
	Pages   [][]byte
}
