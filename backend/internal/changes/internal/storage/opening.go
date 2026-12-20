package storage

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

// Only an exact, owner-scoped decision or activity lookup may use this
// exception. It grants no rights to read book content.
func checkOpening(ctx context.Context, tx pgx.Tx, s state.Scope) error {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM tp_change_sets WHERE book_id=$1 AND user_id=$2 AND id=$3
   AND live_book_id IS NULL AND via='mcp')`, s.BookID, s.UserID, s.OpeningID).Scan(&ok)
	if err != nil {
		return diagnostic.At("storage", "check proposed book", err)
	}
	if !ok {
		return &core.Error{Code: core.NotFound}
	}
	return nil
}

func (r *repository) Openings(ctx context.Context, user string) (map[string]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT id::text,book_id::text FROM tp_change_sets
  WHERE user_id=$1 AND status='held' AND live_book_id IS NULL`, user)
	if err != nil {
		return nil, diagnostic.At("storage", "list proposed books", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var group, book string
		if err = rows.Scan(&group, &book); err != nil {
			return nil, diagnostic.At("storage", "read proposed book", err)
		}
		out[group] = book
	}
	return out, diagnostic.At("storage", "finish proposed books", rows.Err())
}

// A disconnect or scope change while a request waits for a book lock wins
// over its earlier token lookup. Keep the grant locked until book commit.
func checkGrant(ctx context.Context, tx pgx.Tx, s state.Scope, d *state.Delta) error {
	if g := s.Grant; g != nil {
		var allowed bool
		err := tx.QueryRow(ctx, `SELECT access='write' AND hold_changes=$3
    AND CASE WHEN $4 THEN can_create_books AND cardinality(book_ids)<100 ELSE $5::uuid=ANY(book_ids) END
    FROM tp_ai_connections WHERE id=$1 AND user_id=$2 AND expires_at>clock_timestamp() FOR UPDATE`,
			g.ID, g.UserID, g.Hold, g.Creating, s.BookID).Scan(&allowed)
		if errors.Is(err, pgx.ErrNoRows) {
			return &core.Error{Code: core.Unauthenticated}
		}
		if err != nil {
			return diagnostic.At("storage", "lock AI grant", err)
		}
		if !allowed {
			return &core.Error{Code: core.Forbidden}
		}
	}
	if d.GrantConnection == "" {
		return nil
	}
	// A human may still approve a pending book after disconnecting the AI.
	// Never resurrect a connection or extend permissions that were withdrawn.
	tag, err := tx.Exec(ctx, `UPDATE tp_ai_connections SET book_ids=array_append(book_ids,$3::uuid),
   version=version+1, updated_at=clock_timestamp()
   WHERE id=$1 AND user_id=$2 AND can_create_books AND access='write'
    AND expires_at>clock_timestamp() AND cardinality(book_ids)<100
    AND NOT ($3::uuid=ANY(book_ids))`, d.GrantConnection, d.GrantUser, s.BookID)
	if err != nil {
		return diagnostic.At("storage", "authorize created book", err)
	}
	if tag.RowsAffected() != 1 && s.Grant != nil {
		return &core.Error{Code: core.Forbidden}
	}
	return nil
}
