package storage

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// A ticket in album_downloads authorizes one request. This independent,
// renewable lease excludes concurrent streams across application replicas.
// No transaction or pool connection stays open while a client reads a ZIP.
func (r *repository) AlbumLock(ctx context.Context, key string, fn func(context.Context) error) error {
	holder := core.NewID()
	tag, err := r.pool.Exec(ctx, `INSERT INTO album_leases(resource,holder,expires_at)
 VALUES($1,$2,clock_timestamp()+interval '2 minutes')
 ON CONFLICT(resource) DO UPDATE SET holder=excluded.holder, expires_at=excluded.expires_at
 WHERE album_leases.expires_at<=clock_timestamp()`, key, holder)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		if strings.HasPrefix(key, "zip:") {
			return &core.Error{Code: album.DownloadInProgress}
		}
		return &core.Error{Code: album.UploadInProgress}
	}
	live, cancel := context.WithCancelCause(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-live.Done():
				return
			case <-ticker.C:
				renew, stop := context.WithTimeout(live, 10*time.Second)
				n, e := r.pool.Exec(renew, `UPDATE album_leases SET expires_at=clock_timestamp()+interval '2 minutes'
 WHERE resource=$1 AND holder=$2 AND expires_at>clock_timestamp()`, key, holder)
				stop()
				if e != nil || n.RowsAffected() != 1 {
					cancel(errors.Join(e, errors.New("album transfer lease lost")))
					return
				}
			}
		}
	}()
	defer func() {
		cancel(nil)
		<-done
		release, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer stop()
		// If the database is down the lease expires. Never release a new holder.
		_, _ = r.pool.Exec(release, "DELETE FROM album_leases WHERE resource=$1 AND holder=$2", key, holder)
	}()
	err = fn(live)
	if err == nil {
		err = context.Cause(live)
	}
	return err
}
