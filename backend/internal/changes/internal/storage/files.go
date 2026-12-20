package storage

import (
	"context"
	"errors"
	"io/fs"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

func (r *repository) Stage(ctx context.Context, bookID, key, digest string, now time.Time) error {
	if !core.ValidID(bookID) || !core.ValidID(key) {
		return diagnostic.At("storage", "validate file reservation", fs.ErrInvalid)
	}
	_, err := r.pool.Exec(ctx, `INSERT INTO tp_file_objects (book_id, id, digest, status, created_at)
		VALUES ($1, $2, $3, 'writing', $4)`, bookID, key, digest, now)
	return diagnostic.At("storage", "reserve file", err)
}

// Each statement must return exactly one row. Existing references, including
// earlier uploads in an appended proposal, need no rewrite. A missing, foreign,
// mismatched or deleting object aborts the entire book transaction.
const adoptFileSQL = `WITH adopted AS (
	UPDATE tp_file_objects SET status='ready'
	WHERE book_id=$1 AND id=$2 AND digest=$3 AND status='writing' RETURNING 1
) SELECT 1 FROM adopted
UNION ALL SELECT 1 FROM tp_file_objects
	WHERE book_id=$1 AND id=$2 AND digest=$3 AND status='ready'`

func (w *writes) files(bookID string, d *state.Delta) error {
	adopt := func(r core.Record) error {
		if r.Kind != "attachment" {
			return nil
		}
		key := r.Data.String("_object")
		if r.BookID != bookID || !core.ValidID(key) || d.Recreate[r.Key] == r.Version {
			return fs.ErrInvalid
		}
		w.add("adopt file", adoptFileSQL, bookID, key, r.Data.String("_digest"))
		return nil
	}
	for _, r := range d.Records {
		if err := adopt(r); err != nil {
			return err
		}
	}
	for _, g := range d.Groups {
		if g.Status != "held" {
			continue
		}
		for _, op := range g.Pending {
			// Edits and restores may refer to an expired tombstone. They
			// cannot keep the file alive or block a later proposal.
			if op.Before == nil {
				if err := adopt(op.After); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

type fileRef struct{ BookID, Key string }

func (r *repository) Finish(ctx context.Context, key string, remove func(context.Context, string) error) error {
	if !core.ValidID(key) {
		return diagnostic.At("storage", "validate file reservation", fs.ErrInvalid)
	}
	f := fileRef{Key: key}
	err := r.pool.QueryRow(ctx, `SELECT book_id::text FROM tp_file_objects
		WHERE id=$1 AND status='writing'`, key).Scan(&f.BookID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return diagnostic.At("storage", "find file reservation", err)
	}
	_, err = r.reclaim(ctx, f, nil, remove)
	return err
}

// A nil cutoff is Finish, which can only cancel its own unfinished upload.
// Tombstones count until Purge removes them. Only pending creations need a
// separate root. Neither snapshots nor the operation log extend file life.
const reclaimable = `(($1::timestamptz IS NULL AND o.status='writing')
	OR ($1 IS NOT NULL AND (o.status <> 'writing' OR o.created_at <= $1)))
	AND NOT EXISTS (SELECT FROM tp_attachments a
		WHERE a.book_id=o.book_id AND a.data->>'_object'=o.id::text)
	AND NOT EXISTS (SELECT FROM tp_change_sets g, jsonb_array_elements(g.pending) op
		WHERE g.book_id=o.book_id AND g.status='held' AND op->>'Before' IS NULL
		AND op#>>'{After,kind}'='attachment' AND op#>>'{After,data,_object}'=o.id::text)`

func (r *repository) Sweep(ctx context.Context, now time.Time, remove func(context.Context, string) error) (int64, error) {
	cutoff := now.Add(-time.Hour)
	var after *string
	var total int64
	var first error
	for {
		rows, err := r.pool.Query(ctx, `SELECT o.book_id::text, o.id::text FROM tp_file_objects o
			WHERE ($2::uuid IS NULL OR o.id > $2) AND `+reclaimable+` ORDER BY o.id LIMIT 128`, cutoff, after)
		if err != nil {
			return total, diagnostic.At("storage", "list unused files", err)
		}
		page, err := pgx.CollectRows(rows, pgx.RowToStructByPos[fileRef])
		if err != nil {
			return total, diagnostic.At("storage", "read unused files", err)
		}
		if len(page) == 0 {
			return total, first
		}
		for _, f := range page {
			n, failure := r.reclaim(ctx, f, &cutoff, remove)
			total += n
			if failure != nil && first == nil {
				first = failure
			}
			if ctx.Err() != nil {
				return total, diagnostic.At("storage", "sweep files", ctx.Err())
			}
		}
		// Advance even on failure. A later sweep will retry that object.
		after = &page[len(page)-1].Key
	}
}

func (r *repository) reclaim(ctx context.Context, f fileRef, cutoff *time.Time,
	remove func(context.Context, string) error) (int64, error) {
	ok, err := r.claim(ctx, f, cutoff)
	if !ok || err != nil {
		return 0, err
	}
	// No connection or book lock is held across storage I/O. Concurrent
	// workers can repeat the idempotent deletion, but count it only once.
	if err = remove(ctx, f.Key); err != nil {
		return 0, diagnostic.At("storage", "delete file", err)
	}
	tag, err := r.pool.Exec(ctx, `DELETE FROM tp_file_objects
		WHERE book_id=$1 AND id=$2 AND status='deleting'`, f.BookID, f.Key)
	return tag.RowsAffected(), diagnostic.At("storage", "forget deleted file", err)
}

func (r *repository) claim(ctx context.Context, f fileRef, cutoff *time.Time) (bool, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return false, diagnostic.At("storage", "begin file cleanup", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err = lockBook(ctx, tx, f.BookID); err != nil {
		return false, err
	}
	// A save may have committed while we waited. Recheck after the lock,
	// then fence off adoption before the first irreversible external call.
	tag, err := tx.Exec(ctx, `UPDATE tp_file_objects o SET status='deleting'
		WHERE o.book_id=$2 AND o.id=$3 AND `+reclaimable, cutoff, f.BookID, f.Key)
	if err != nil {
		return false, diagnostic.At("storage", "mark file for deletion", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	if err = tx.Commit(ctx); err != nil {
		return false, diagnostic.At("storage", "commit file cleanup", err)
	}
	return true, nil
}
