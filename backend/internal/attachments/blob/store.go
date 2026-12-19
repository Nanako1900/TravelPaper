// Package blob stores immutable attachment objects on private disk or S3.
package blob

import (
	"bytes"
	"context"
	"io"
	"io/fs"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

// Validate before touching either backend. No path or caller's filename is
// ever part of an object name.
type store struct{ backend object.Store }

func checkKey(ctx context.Context, key string) error {
	if !core.ValidID(key) {
		return fs.ErrInvalid
	}
	return ctx.Err()
}

func (s store) Put(ctx context.Context, key string, data []byte) error {
	if err := checkKey(ctx, key); err != nil {
		return err
	}
	if len(data) > object.MaxObjectBytes {
		return fs.ErrInvalid
	}
	return diagnostic.At("attachments", "write object", s.backend.Put(ctx, key, data))
}

func (s store) Get(ctx context.Context, key string) ([]byte, error) {
	if err := checkKey(ctx, key); err != nil {
		return nil, err
	}
	data, err := s.backend.Get(ctx, key)
	return data, diagnostic.At("attachments", "read object", err)
}

func (s store) Delete(ctx context.Context, key string) error {
	if err := checkKey(ctx, key); err != nil {
		return err
	}
	return diagnostic.At("attachments", "delete object", s.backend.Delete(ctx, key))
}

// A size of -1 denotes a response without Content-Length. Always enforce the
// byte limit on the stream too, and never return partial data on error.
func readObject(ctx context.Context, r io.Reader, size int64) ([]byte, error) {
	if size < -1 || size > object.MaxObjectBytes {
		return nil, fs.ErrInvalid
	}
	var b bytes.Buffer
	if size > 0 {
		b.Grow(int(size) + bytes.MinRead)
	}
	n, err := b.ReadFrom(io.LimitReader(r, object.MaxObjectBytes+1))
	if err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if n > object.MaxObjectBytes {
		return nil, fs.ErrInvalid
	}
	if size >= 0 && n != size {
		return nil, io.ErrUnexpectedEOF
	}
	return b.Bytes(), nil
}
