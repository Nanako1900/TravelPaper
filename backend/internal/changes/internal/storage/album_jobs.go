package storage

import (
	"context"
	"errors"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/jackc/pgx/v5"
)

const albumExpired = `(state='uploading' AND created_at<=now()-interval '24 hours')
 OR (state='deleted' AND deleted_at<=now()-interval '720 hours')`

func (r *repository) AlbumPreview(ctx context.Context, render func(context.Context, album.Photo) (int, int, string, error)) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Claim by scheduling the retry before doing any I/O. A crash leaves a
	// bounded lease, never a permanent pending record.
	p, err := scanPhoto(tx.QueryRow(ctx, `SELECT `+photoCols+`,'','' FROM album_photos p WHERE state='ready' AND preview='pending'
 AND preview_after<=now()
 AND NOT EXISTS (SELECT FROM album_leases WHERE resource=p.id::text AND expires_at>now())
 ORDER BY preview_after,id LIMIT 1 FOR UPDATE SKIP LOCKED`))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var attempts int
	// A process may have exited after its last claim and before recording
	// the outcome. Retire the expired third lease without decoding again.
	err = tx.QueryRow(ctx, `UPDATE album_photos SET
 preview=CASE WHEN preview_attempts>=3 THEN 'none' ELSE preview END,needs_client_preview=preview_attempts>=3,
 preview_attempts=least(preview_attempts+1,3),preview_after=now()+interval '2 minutes'
 WHERE id=$1 RETURNING preview_attempts,preview`, p.ID).Scan(&attempts, &p.Preview)
	if err != nil {
		return false, err
	}
	if err = tx.Commit(ctx); err != nil {
		return false, err
	}
	if p.Preview == "none" {
		return true, nil
	}
	err = r.AlbumLock(ctx, p.ID, func(ctx context.Context) error {
		var live bool
		if e := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT FROM album_photos WHERE id=$1 AND state='ready' AND preview='pending')`, p.ID).Scan(&live); e != nil || !live {
			return e
		}
		w, h, state, e := render(ctx, p)
		if e != nil {
			state = "none"
			if attempts < 3 && !errors.Is(e, album.ErrDecodeBudget) {
				state = "pending"
			}
		}
		_, saveErr := r.pool.Exec(ctx, `UPDATE album_photos SET preview=$2,width=coalesce(nullif($3,0),width),height=coalesce(nullif($4,0),height),
 needs_client_preview=($2='none'),
 preview_after=now()+interval '10 seconds' WHERE id=$1 AND preview='pending' AND preview_attempts=$5`, p.ID, state, w, h, attempts)
		return errors.Join(e, saveErr)
	})
	return true, err
}

func (r *repository) AlbumClean(ctx context.Context, remove func(context.Context, album.Photo) error) error {
	// Release row locks between batches and leave locked rows to the
	// concurrent cleaner or the next sweep. Never hold locks over file I/O.
	const batch = 200
	for _, query := range []string{
		"DELETE FROM album_leases WHERE resource IN (SELECT resource FROM album_leases WHERE expires_at<=now() ORDER BY expires_at LIMIT $1 FOR UPDATE SKIP LOCKED)",
		`DELETE FROM album_downloads WHERE ticket_hash IN (SELECT ticket_hash FROM album_downloads
 WHERE expires_at<=now() ORDER BY expires_at LIMIT $1 FOR UPDATE SKIP LOCKED)`,
		`DELETE FROM album_photos WHERE id IN (SELECT id FROM album_photos
 WHERE ` + albumExpired + ` ORDER BY book_id,id LIMIT $1 FOR UPDATE SKIP LOCKED)`,
	} {
		for {
			n, err := r.pool.Exec(ctx, query, batch)
			if err != nil {
				return err
			}
			if n.RowsAffected() < batch {
				break
			}
		}
	}
	var failures error
	for ctx.Err() == nil {
		var p album.Photo
		err := r.pool.QueryRow(ctx, `UPDATE album_cleanup SET retry_at=now()+interval '5 minutes'
 WHERE photo_id=(SELECT photo_id FROM album_cleanup WHERE retry_at<=now() ORDER BY retry_at LIMIT 1 FOR UPDATE SKIP LOCKED)
 RETURNING book_id::text,photo_id::text`).Scan(&p.Book, &p.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return failures
		}
		if err != nil {
			return err
		}
		err = r.AlbumLock(ctx, p.ID, func(ctx context.Context) error {
			if e := remove(ctx, p); e != nil {
				return e
			}
			_, e := r.pool.Exec(ctx, "DELETE FROM album_cleanup WHERE photo_id=$1", p.ID)
			return e
		})
		if err != nil {
			failures = err
		}
	}
	return ctx.Err()
}

func detachAlbum(ctx context.Context, tx pgx.Tx, book, id, member string, now time.Time) error {
	_, err := tx.Exec(ctx, `UPDATE album_photos SET item_id=NULL,version=version+1,updated_at=$3,updated_by_member_id=$4
 WHERE book_id=$1 AND item_id=$2`, book, id, now, member)
	return err
}
