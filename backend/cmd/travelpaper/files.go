package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/blob"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/config"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

func fileStore(c config.Config) (object.Store, error) {
	s := c.Storage
	switch s.Driver {
	case "s3":
		return blob.OpenS3(blob.S3Config{
			Endpoint: s.Endpoint, Region: s.Region, Bucket: s.Bucket,
			AccessKey: s.AccessKey, SecretKey: s.SecretKey,
		})
	case "local":
		files, err := blob.OpenLocal(s.Dir)
		if err != nil {
			return nil, err
		}
		if c.StaticDir != "" {
			// Use the same absolute, cleaned directory as OpenLocal. The static
			// root, in contrast, is passed directly to the operating system.
			path, err := filepath.Abs(s.Dir)
			if err == nil {
				err = separateRoots(path, c.StaticDir)
			}
			if err != nil {
				return nil, diagnostic.At("attachments", "isolate files from STATIC_DIR", err)
			}
		}
		return files, nil
	default:
		return nil, diagnostic.At("attachments", "select storage", fs.ErrInvalid)
	}
}

// Resolve aliases in either tree and compare directory identities, including
// on case-insensitive volumes. A string prefix alone can miss both.
func separateRoots(a, b string) error {
	for _, pair := range [][2]string{{a, b}, {b, a}} {
		root, err := os.Stat(pair[0])
		if err != nil {
			return err
		}
		path, err := filepath.EvalSymlinks(pair[1])
		if err != nil {
			return err
		}
		path, err = filepath.Abs(path)
		if err != nil {
			return err
		}
		for {
			info, err := os.Stat(path)
			if err != nil {
				return err
			}
			if os.SameFile(root, info) {
				return fs.ErrPermission
			}
			parent := filepath.Dir(path)
			if parent == path {
				break
			}
			path = parent
		}
	}
	return nil
}

type maintenanceJob struct {
	feedback func(context.Context) error
	album    func(context.Context) error
	purge    func(context.Context) (int64, error)
	registry object.Registry
	files    object.Store
	logger   *slog.Logger
}

// First commit expiry in PostgreSQL. Sweep then checks every remaining
// reference under the book lock and retries any interrupted file deletions.
func (j maintenanceJob) run(ctx context.Context) (int64, error) {
	rows, err := j.purge(ctx)
	var removed int64
	if err == nil {
		removed, err = j.registry.Sweep(ctx, time.Now().UTC(), j.files.Delete)
		err = diagnostic.At("attachments", "reclaim unused files", err)
	}
	// The album owns its own reservations and durable deletion queue.
	// A broken attachment must not keep uploads above quota indefinitely.
	if j.feedback != nil {
		err = errors.Join(err, diagnostic.At("feedback", "expire feedback", j.feedback(ctx)))
	}
	if j.album != nil {
		err = errors.Join(err, diagnostic.At("album", "remove expired files", j.album(ctx)))
	}
	if err != nil {
		return rows, err
	}
	j.logger.Info("cleanup complete", "rows", rows, "objects", removed)
	return rows, nil
}
