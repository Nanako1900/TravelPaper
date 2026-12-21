package blob

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestLocalAlbumAtomicReplacement(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "objects")
	files, ok := disk(t, dir).(album.Files)
	if !ok {
		t.Fatal("local store must provide album access")
	}
	key := album.Key{Book: core.NewID(), ID: core.NewID(), Part: album.Preview}
	put := func(ctx context.Context, data string) error {
		return files.PutAlbum(ctx, key, strings.NewReader(data), 6)
	}
	check := func(want string) {
		t.Helper()
		r, err := files.OpenAlbum(t.Context(), key, 1, 4)
		requireError(t, err, nil)
		data, err := io.ReadAll(r)
		requireError(t, r.Close(), nil)
		requireError(t, err, nil)
		if string(data) != want {
			t.Fatalf("partial or stale object %q", data)
		}
		_, err = os.Stat(filepath.Join(dir, "album", key.Book, key.ID, key.Part+".part"))
		requireError(t, err, fs.ErrNotExist)
	}
	requireError(t, put(t.Context(), "abcdef"), nil)
	requireError(t, put(t.Context(), "abc"), io.EOF)
	check("bcde")
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	requireError(t, put(stopped, "654321"), context.Canceled)
	check("bcde")
	requireError(t, put(t.Context(), "123456"), nil)
	check("2345")
	if r, err := files.OpenAlbum(t.Context(), key, 3, 4); r != nil || !errors.Is(err, fs.ErrInvalid) {
		t.Fatal("out-of-range read allowed")
	}
}
