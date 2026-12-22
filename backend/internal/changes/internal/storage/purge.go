package storage

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

// Purge returns the number of directly deleted rows, excluding cascades.
// Retain operation history until the book itself reaches its deadline.
func (r *repository) Purge(ctx context.Context, now time.Time) (int64, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return 0, diagnostic.At("storage", "begin cleanup", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	books, err := expiredBooks(ctx, tx, now)
	if err != nil {
		return 0, diagnostic.At("storage", "find expired records", err)
	}
	var total int64
	for _, id := range books {
		if err = lockBook(ctx, tx, id); err != nil {
			return 0, err
		}
		// The candidate may have been restored while waiting for the lock.
		rows, deleteErr := tx.Exec(ctx, `DELETE FROM tp_entities WHERE book_id = $2 AND `+expired, now, id)
		if deleteErr != nil {
			return 0, diagnostic.At("storage", "purge tombstones", deleteErr)
		}
		total += rows.RowsAffected()
		rows, deleteErr = tx.Exec(ctx, `DELETE FROM tp_trash WHERE book_id = $1 AND expires_at <= $2`, id, now)
		if deleteErr != nil {
			return 0, diagnostic.At("storage", "purge trash", deleteErr)
		}
		total += rows.RowsAffected()
		// The latest automatic save per destination date survives up to
		// one year. Never count a named save against that daily allowance.
		rows, deleteErr = tx.Exec(ctx, "DELETE FROM tp_snapshots s WHERE book_id=$2 AND "+expiredSnapshot, now, id)
		if deleteErr != nil {
			return 0, diagnostic.At("storage", "purge automatic snapshots", deleteErr)
		}
		total += rows.RowsAffected()
	}
	for _, q := range []struct{ step, sql string }{
		{"purge replays", `DELETE FROM tp_idempotency_keys WHERE expires_at <= $1`},
		{"purge sessions", `DELETE FROM tp_sessions WHERE expires_at <= $1`},
		{"purge App codes", `DELETE FROM tp_app_codes WHERE expires_at <= $1`},
		{"purge App sessions", `DELETE FROM tp_app_sessions WHERE expires_at <= $1`},
		{"purge discarded openings", `DELETE FROM tp_change_sets
			WHERE live_book_id IS NULL AND status='discarded' AND updated_at <= $1::timestamptz - interval '720 hours'`},
		{"purge login states", `DELETE FROM tp_login_states WHERE expires_at <= $1`},
		{"purge session retries", `DELETE FROM tp_session_replays WHERE expires_at <= $1`},
		{"purge authorization codes", `DELETE FROM tp_oauth_codes WHERE expires_at <= $1`},
		{"purge AI connections", `DELETE FROM tp_ai_connections WHERE expires_at <= $1`},
		{"purge access tokens", `DELETE FROM tp_oauth_tokens WHERE kind = 'access' AND expires_at <= $1`},
	} {
		tag, execErr := tx.Exec(ctx, q.sql, now)
		if execErr != nil {
			return 0, diagnostic.At("storage", q.step, execErr)
		}
		total += tag.RowsAffected()
	}
	clients, err := purgeClients(ctx, tx, now)
	if err != nil {
		return 0, diagnostic.At("storage", "purge unused public clients", err)
	}
	total += clients
	if err = tx.Commit(ctx); err != nil {
		return 0, diagnostic.At("storage", "commit cleanup", err)
	}
	return total, nil
}

// The foreign keys cascade on delete. Skip registrations in the middle of
// issuing a grant. Once locked, use a fresh READ COMMITTED snapshot in case
// a code or connection was committed between candidate selection and locking.
func purgeClients(ctx context.Context, tx pgx.Tx, now time.Time) (int64, error) {
	const unused = `NOT EXISTS (SELECT FROM tp_ai_connections a WHERE a.client_id=c.id)
 AND NOT EXISTS (SELECT FROM tp_oauth_codes o WHERE o.client_id=c.id)`
	rows, err := tx.Query(ctx, `SELECT c.id::text FROM tp_oauth_clients c
 WHERE c.created_at <= $1::timestamptz - interval '24 hours' AND `+unused+`
 FOR UPDATE OF c SKIP LOCKED`, now)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(ids) == 0 {
		return 0, err
	}
	deleted, err := tx.Exec(ctx, `DELETE FROM tp_oauth_clients c WHERE c.id=ANY($1::text[]::uuid[]) AND `+unused, ids)
	return deleted.RowsAffected(), err
}

// Keep one version counter per currency until the book itself expires.
// A later PUT still has to reject edits of a rate that was undone months ago.
const expired = `((kind = 'book' AND deleted_at <= $1::timestamptz - interval '168 hours')
	OR (kind NOT IN ('book', 'rate', 'journal') AND deleted_at <= $1::timestamptz - interval '720 hours'))`

const expiredSnapshot = `s.kind NOT IN ('manual','final') AND s.created_at <= $1::timestamptz - interval '720 hours'
	AND (s.created_at <= $1::timestamptz - interval '8760 hours' OR EXISTS (
		SELECT 1 FROM tp_snapshots keep WHERE keep.book_id=s.book_id AND keep.local_day=s.local_day
		 AND keep.kind NOT IN ('manual','final') AND keep.seq>s.seq))`

func expiredBooks(ctx context.Context, tx pgx.Tx, now time.Time) ([]string, error) {
	// All cleanup jobs acquire multiple book locks in the same order.
	rows, err := tx.Query(ctx, `SELECT book_id::text FROM tp_trash WHERE expires_at <= $1
		UNION SELECT book_id::text FROM tp_entities WHERE `+expired+`
		UNION SELECT book_id::text FROM tp_snapshots s WHERE `+expiredSnapshot+` ORDER BY 1`, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
