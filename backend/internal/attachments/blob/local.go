package blob

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

type local struct {
	dir      string
	identity os.FileInfo
	writes   sync.RWMutex
}

// OpenLocal creates the private directory as necessary. Never silently change
// the permissions of an operator-supplied directory shared with other users.
func OpenLocal(dir string) (object.Store, error) {
	const step = "open object directory"
	if strings.TrimSpace(dir) == "" {
		return nil, diagnostic.At("attachments", step, fs.ErrInvalid)
	}
	path, err := filepath.Abs(dir)
	if err != nil {
		return nil, diagnostic.At("attachments", step, err)
	}
	if err = os.MkdirAll(path, 0o700); err != nil {
		return nil, diagnostic.At("attachments", step, err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, diagnostic.At("attachments", step, err)
	}
	if !info.IsDir() || info.Mode().Perm() != 0o700 {
		return nil, diagnostic.At("attachments", step, fs.ErrPermission)
	}
	backend := &local{dir: path, identity: info}
	root, err := backend.open()
	if err != nil {
		return nil, diagnostic.At("attachments", step, err)
	}
	_ = root.Close()
	return store{backend: backend}, nil
}

// Pin the directory identity across operations without retaining an open
// descriptor for the lifetime of the service.
func (s *local) open() (*os.Root, error) {
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return nil, err
	}
	info, err := root.Stat(".")
	if err == nil && (!os.SameFile(s.identity, info) || info.Mode().Perm() != 0o700) {
		err = fs.ErrPermission
	}
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	return root, nil
}

func partial(key string) string { return ".partial-" + key }

func (s *local) Put(ctx context.Context, key string, data []byte) error {
	// Deletion also reclaims a crashed writer's temporary file. Do not let
	// it unlink the name of an active writer. Distinct writers run in parallel.
	s.writes.RLock()
	defer s.writes.RUnlock()
	return s.save(ctx, key, bytes.NewReader(data), int64(len(data)), false)
}

// Publish only after the complete stream is synced and closed. A renewable
// album lease allows replacement, whereas attachment keys are immutable.
func (s *local) save(ctx context.Context, key string, r io.Reader, n int64, replace bool) error {
	root, err := s.open()
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	tmp := partial(key)
	if replace {
		tmp = key + ".part"
		if err = root.MkdirAll(filepath.Dir(key), 0o700); err != nil {
			return err
		}
		if err = root.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if replace {
		defer func() { _ = root.Remove(tmp) }()
	}
	if _, err = io.CopyN(f, r, n); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if replace {
		if err = errors.Join(err, closeErr, ctx.Err()); err != nil {
			return err
		}
		return root.Rename(tmp, key)
	}
	if err = cmp.Or(err, closeErr, ctx.Err()); err == nil {
		err = root.Link(tmp, key)
	}
	return errors.Join(err, root.Remove(tmp))
}

func regular(root *os.Root, name string) (os.FileInfo, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fs.ErrInvalid
	}
	return info, nil
}

func (s *local) openRegular(key string) (*os.File, os.FileInfo, error) {
	root, err := s.open()
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = root.Close() }()
	info, err := regular(root, key)
	if err != nil {
		return nil, nil, err
	}
	f, err := root.Open(key)
	return f, info, err
}

func (s *local) Get(ctx context.Context, key string) ([]byte, error) {
	f, original, err := s.openRegular(key)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(original, info) {
		return nil, fs.ErrInvalid
	}
	return readObject(ctx, f, info.Size())
}

func (s *local) Delete(ctx context.Context, key string) error {
	s.writes.Lock()
	defer s.writes.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := s.open()
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	for _, name := range []string{key, partial(key)} {
		if _, err = regular(root, name); err == nil {
			err = root.Remove(name)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}
