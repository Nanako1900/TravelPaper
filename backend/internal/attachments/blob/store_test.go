package blob

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func both(t *testing.T, run func(*testing.T, object.Store)) {
	t.Helper()
	t.Run("disk", func(t *testing.T) {
		run(t, disk(t, filepath.Join(t.TempDir(), "objects")))
	})
	t.Run("s3", func(t *testing.T) {
		run(t, fakeBucket(t))
	})
}

func disk(t *testing.T, dir string) object.Store {
	t.Helper()
	s, err := OpenLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func requireError(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("got error type %T, want %v", err, want)
	}
}

func requireContent(t *testing.T, s object.Store, key string, want []byte) {
	t.Helper()
	got, err := s.Get(t.Context(), key)
	requireError(t, err, nil)
	if !bytes.Equal(got, want) {
		t.Fatal("object content changed")
	}
}

func requireMissing(t *testing.T, s object.Store, key string) {
	t.Helper()
	got, err := s.Get(t.Context(), key)
	requireError(t, err, fs.ErrNotExist)
	if got != nil {
		t.Fatal("returned bytes for a missing object")
	}
}

func TestStoreRoundTrip(t *testing.T) {
	both(t, func(t *testing.T, s object.Store) {
		ctx := t.Context()
		for _, want := range [][]byte{nil, []byte("示例之旅"), {0xff, 0, 1, 0x80, 0xfe}} {
			key := core.NewID()
			requireMissing(t, s, key)
			data := bytes.Clone(want)
			requireError(t, s.Put(ctx, key, data), nil)
			clear(data)
			got, err := s.Get(ctx, key)
			requireError(t, err, nil)
			if !bytes.Equal(got, want) {
				t.Fatal("incorrect object bytes")
			}
			clear(got)
			requireError(t, s.Put(ctx, key, []byte("星原")), fs.ErrExist)
			requireContent(t, s, key, want)
			requireError(t, s.Delete(ctx, key), nil)
			requireMissing(t, s, key)
			requireError(t, s.Delete(ctx, key), nil)
		}
	})
}

func TestStoreSizeLimit(t *testing.T) {
	both(t, func(t *testing.T, s object.Store) {
		ctx := t.Context()
		key := core.NewID()
		data := bytes.Repeat([]byte{0xfa}, object.MaxObjectBytes+1)
		requireError(t, s.Put(ctx, key, data), fs.ErrInvalid)
		requireMissing(t, s, key)
		data = data[:object.MaxObjectBytes]
		requireError(t, s.Put(ctx, key, data), nil)
		requireContent(t, s, key, data)
		requireError(t, s.Delete(ctx, key), nil)
	})
}

func TestStoreCanonicalKeysOnly(t *testing.T) {
	both(t, func(t *testing.T, s object.Store) {
		ctx := t.Context()
		key, data := core.NewID(), []byte("雾川")
		requireError(t, s.Put(ctx, key, data), nil)
		for _, bad := range []string{
			"", ".", "..", "../" + key, "/" + key, "./" + key, "..%2f" + key,
			"星原.pdf", key + "/..", key + "\x00", `..\` + key, key[:14] + "4" + key[15:],
			"{" + key + "}", "F" + key[1:], key[:19] + "0" + key[20:],
		} {
			requireError(t, s.Put(ctx, bad, data), fs.ErrInvalid)
			body, err := s.Get(ctx, bad)
			requireError(t, err, fs.ErrInvalid)
			if body != nil {
				t.Fatal("invalid key returned content")
			}
			requireError(t, s.Delete(ctx, bad), fs.ErrInvalid)
		}
		requireContent(t, s, key, data)
	})
}

func TestStoreCanceled(t *testing.T) {
	both(t, func(t *testing.T, s object.Store) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		key, data := core.NewID(), []byte("星原")
		_, missingErr := s.Get(ctx, key)
		requireError(t, missingErr, context.Canceled)
		requireError(t, s.Put(ctx, key, data), context.Canceled)
		requireMissing(t, s, key)
		requireError(t, s.Put(t.Context(), key, data), nil)
		body, err := s.Get(ctx, key)
		requireError(t, err, context.Canceled)
		if body != nil {
			t.Fatal("canceled read returned content")
		}
		requireError(t, s.Delete(ctx, key), context.Canceled)
		requireContent(t, s, key, data)
	})
}

func TestStoreConcurrentCreate(t *testing.T) {
	both(t, func(t *testing.T, s object.Store) {
		key := core.NewID()
		const writers = 12
		type result struct {
			content []byte
			err     error
		}
		start := make(chan struct{})
		done := make(chan result, writers)
		for i := range uint8(writers) {
			go func() {
				content := bytes.Repeat([]byte{i}, 512<<10)
				<-start
				done <- result{content, s.Put(t.Context(), key, content)}
			}()
		}
		close(start)
		var winner []byte
		for range writers {
			r := <-done
			if r.err != nil {
				requireError(t, r.err, fs.ErrExist)
			} else if winner == nil {
				winner = r.content
			} else {
				t.Error("more than one successful writer")
			}
		}
		if winner == nil {
			t.Fatal("no successful writer")
		}
		requireContent(t, s, key, winner)
	})
}

func TestObjectRejectsInconsistentLength(t *testing.T) {
	for _, size := range []int64{0, 2} {
		got, err := readObject(t.Context(), bytes.NewReader([]byte{1}), size)
		requireError(t, err, io.ErrUnexpectedEOF)
		if got != nil {
			t.Fatal("length mismatch returned data")
		}
	}
}
