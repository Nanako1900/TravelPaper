package blob

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestLocalPrivateFiles(t *testing.T) {
	dir, key := filepath.Join(t.TempDir(), "files", "objects"), core.NewID()
	s := disk(t, dir)
	ctx, data := t.Context(), []byte("示例之旅")
	requireError(t, s.Put(ctx, key, data), nil)
	requireError(t, s.Put(ctx, key, []byte("雾川")), fs.ErrExist)
	for path, mode := range map[string]fs.FileMode{
		filepath.Dir(dir): 0o700, dir: 0o700, filepath.Join(dir, key): 0o600,
	} {
		info, err := os.Lstat(path)
		requireError(t, err, nil)
		if info.Mode().Perm() != mode {
			t.Errorf("mode %o, want %o", info.Mode().Perm(), mode)
		}
	}
	files, err := os.ReadDir(dir)
	requireError(t, err, nil)
	if len(files) != 1 || files[0].Name() != key {
		t.Fatal("unexpected filename or a leaked staging file")
	}
	reopened := disk(t, dir)
	requireContent(t, reopened, key, data)
	requireError(t, reopened.Delete(ctx, key), nil)
	files, err = os.ReadDir(dir)
	requireError(t, err, nil)
	if len(files) != 0 {
		t.Fatal("deleted file remains on disk")
	}
}

func TestLocalDirectoryValidation(t *testing.T) {
	base := t.TempDir()
	_, err := OpenLocal("")
	requireError(t, err, fs.ErrInvalid)
	private := filepath.Join(base, "private")
	requireError(t, os.Mkdir(private, 0o700), nil)
	link := filepath.Join(base, "linked")
	requireError(t, os.Symlink(private, link), nil)
	_, err = OpenLocal(link)
	requireError(t, err, fs.ErrPermission)
	shared := filepath.Join(base, "shared")
	requireError(t, os.Mkdir(shared, 0o700), nil)
	root, err := os.OpenRoot(base)
	requireError(t, err, nil)
	defer func() { _ = root.Close() }()
	requireError(t, root.Chmod("shared", 0o750), nil)
	_, err = OpenLocal(shared)
	requireError(t, err, fs.ErrPermission)
}

func TestLocalRejectsReplacedDirectory(t *testing.T) {
	base := t.TempDir()
	dir, key := filepath.Join(base, "objects"), core.NewID()
	s := disk(t, dir)
	requireError(t, os.Rename(dir, filepath.Join(base, "previous")), nil)
	other := disk(t, dir)
	data := []byte("星原")
	requireError(t, other.Put(t.Context(), key, data), nil)
	body, err := s.Get(t.Context(), key)
	requireError(t, err, fs.ErrPermission)
	if body != nil {
		t.Fatal("read from replacement directory")
	}
	requireError(t, s.Put(t.Context(), core.NewID(), data), fs.ErrPermission)
	requireError(t, s.Delete(t.Context(), key), fs.ErrPermission)
	requireContent(t, other, key, data)
}

func TestLocalRejectsLinksAndDirectories(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "objects")
	s := disk(t, dir)
	ctx, key, data := t.Context(), core.NewID(), []byte("星原")
	requireError(t, s.Put(ctx, key, data), nil)
	outside := filepath.Join(base, "outside")
	requireError(t, os.WriteFile(outside, data, 0o600), nil)
	inner, outer, folder := core.NewID(), core.NewID(), core.NewID()
	requireError(t, os.Symlink(key, filepath.Join(dir, inner)), nil)
	requireError(t, os.Symlink(outside, filepath.Join(dir, outer)), nil)
	requireError(t, os.Mkdir(filepath.Join(dir, folder), 0o700), nil)
	for _, name := range []string{inner, outer, folder} {
		body, err := s.Get(ctx, name)
		requireError(t, err, fs.ErrInvalid)
		if body != nil {
			t.Fatal("read a non-regular file")
		}
		requireError(t, s.Put(ctx, name, []byte("雾川")), fs.ErrExist)
		requireError(t, s.Delete(ctx, name), fs.ErrInvalid)
	}
	requireContent(t, s, key, data)
	root, err := os.OpenRoot(base)
	requireError(t, err, nil)
	defer func() { _ = root.Close() }()
	got, err := root.ReadFile("outside")
	requireError(t, err, nil)
	if !bytes.Equal(got, data) {
		t.Fatal("external file changed")
	}
}

func TestLocalCleanupAfterInterruptedUpload(t *testing.T) {
	dir, key := filepath.Join(t.TempDir(), "objects"), core.NewID()
	s := disk(t, dir)
	path := filepath.Join(dir, partial(key))
	requireError(t, os.WriteFile(path, []byte("星原"), 0o600), nil)
	requireMissing(t, s, key)
	requireError(t, s.Put(t.Context(), key, []byte("雾川")), fs.ErrExist)
	requireError(t, s.Delete(t.Context(), key), nil)
	_, err := os.Stat(path)
	requireError(t, err, fs.ErrNotExist)
	requireError(t, s.Put(t.Context(), key, []byte("雾川")), nil)
}

func TestLocalOversizedFile(t *testing.T) {
	dir, key := filepath.Join(t.TempDir(), "objects"), core.NewID()
	s := disk(t, dir)
	requireError(t, s.Put(t.Context(), key, []byte{1}), nil)
	requireError(t, os.Truncate(filepath.Join(dir, key), object.MaxObjectBytes+1), nil)
	body, err := s.Get(t.Context(), key)
	requireError(t, err, fs.ErrInvalid)
	if body != nil {
		t.Fatal("oversized file returned bytes")
	}
}
