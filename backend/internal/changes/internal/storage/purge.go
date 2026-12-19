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
	}
	for _, q := range []struct{ step, sql string }{
		{"purge replays", `DELETE FROM tp_idempotency_keys WHERE expires_at <= $1`},
		{"purge sessions", `DELETE FROM tp_sessions WHERE expires_at <= $1`},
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
	if err = tx.Commit(ctx); err != nil {
		return 0, diagnostic.At("storage", "commit cleanup", err)
	}
	return total, nil
}

// Keep one version counter per currency until the book itself expires.
// A later PUT still has to reject edits of a rate that was undone months ago.
const expired = `((kind = 'book' AND deleted_at <= $1::timestamptz - interval '168 hours')
	OR (kind NOT IN ('book', 'rate') AND deleted_at <= $1::timestamptz - interval '720 hours'))`

func expiredBooks(ctx context.Context, tx pgx.Tx, now time.Time) ([]string, error) {
	// All cleanup jobs acquire multiple book locks in the same order.
	rows, err := tx.Query(ctx, `SELECT book_id::text FROM tp_trash WHERE expires_at <= $1
		UNION SELECT book_id::text FROM tp_entities WHERE `+expired+` ORDER BY 1`, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
