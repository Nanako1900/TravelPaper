package session

import (
	"context"
	"errors"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/oauth"
	"github.com/jackc/pgx/v5"
)

const connectionColumns = `c.id::text, p.client_name, c.book_ids::text[], c.access,
	c.can_create_books, c.hold_changes, c.last_used_at, c.version, c.created_at, c.updated_at`

const ownerConnections = `SELECT ` + connectionColumns + ` FROM tp_ai_connections c
	JOIN tp_oauth_clients p ON p.id = c.client_id
	WHERE c.user_id = $1 AND c.expires_at > clock_timestamp()`

func readConnection(row pgx.Row) (oauth.Connection, error) {
	var c oauth.Connection
	err := row.Scan(&c.ID, &c.ClientName, &c.BookIDs, &c.Access, &c.CanCreateBooks,
		&c.HoldChanges, &c.LastUsedAt, &c.Version, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return oauth.Connection{}, err
	}
	c.CreatedAt, c.UpdatedAt = c.CreatedAt.UTC(), c.UpdatedAt.UTC()
	if c.LastUsedAt != nil {
		*c.LastUsedAt = c.LastUsedAt.UTC()
	}
	return c, nil
}

// Connections lists only the owner's live grants, newest first.
func (s Reader) Connections(ctx context.Context, userID string) ([]oauth.Connection, error) {
	if !core.ValidID(userID) {
		return nil, unauthenticated()
	}
	rows, err := s.pool.Query(ctx, ownerConnections+` ORDER BY c.created_at DESC, c.id DESC`, userID)
	if err != nil {
		return nil, diagnostic.At("session", "list connections", err)
	}
	result, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (oauth.Connection, error) {
		return readConnection(row)
	})
	if err != nil {
		return nil, diagnostic.At("session", "read connections", err)
	}
	return result, nil
}

// PatchConnection applies validated settings to the current version. The
// owner check and row lock also guard against a concurrent scope expansion
// when the client creates a new book.
func (s Reader) PatchConnection(ctx context.Context, userID, id string, version int64, patch core.Data) (oauth.Connection, error) {
	tx, err := s.lockConnection(ctx, userID, id, version)
	if err != nil {
		return oauth.Connection{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// A present empty selection clears access even when represented by a
	// nil slice. Only an omitted field preserves the previous selection.
	books, selected := patch["book_ids"]
	c, err := readConnection(tx.QueryRow(ctx, `UPDATE tp_ai_connections c SET
		book_ids = CASE WHEN $7 THEN coalesce($3::text[]::uuid[], '{}') ELSE c.book_ids END,
		access = coalesce($4, c.access), can_create_books = coalesce($5, c.can_create_books),
		hold_changes = coalesce($6, c.hold_changes), version = c.version + 1, updated_at = clock_timestamp()
		FROM tp_oauth_clients p WHERE c.user_id = $1 AND c.id = $2 AND c.client_id = p.id
		RETURNING `+connectionColumns, userID, id, books, patch["access"],
		patch["can_create_books"], patch["hold_changes"], selected))
	if err != nil {
		return oauth.Connection{}, diagnostic.At("session", "update connection", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return oauth.Connection{}, diagnostic.At("session", "commit connection update", err)
	}
	return c, nil
}

// DeleteConnection immediately revokes all access and refresh tokens.
func (s Reader) DeleteConnection(ctx context.Context, userID, id string, version int64) error {
	tx, err := s.lockConnection(ctx, userID, id, version)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `DELETE FROM tp_ai_connections WHERE user_id = $1 AND id = $2`, userID, id)
	if err != nil {
		return diagnostic.At("session", "delete connection", err)
	}
	return diagnostic.At("session", "commit connection deletion", tx.Commit(ctx))
}

// The caller owns the transaction only on success. In particular the current
// version is returned on conflict only after checking the grant's owner.
func (s Reader) lockConnection(ctx context.Context, userID, id string, version int64) (pgx.Tx, error) {
	if !core.ValidID(userID) || !core.ValidID(id) {
		return nil, &core.Error{Code: core.NotFound}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, diagnostic.At("session", "begin connection edit", err)
	}
	c, err := readConnection(tx.QueryRow(ctx, ownerConnections+` AND c.id = $2 FOR UPDATE OF c`, userID, id))
	if err == nil && c.Version == version {
		return tx, nil
	}
	_ = tx.Rollback(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, &core.Error{Code: core.NotFound}
	}
	if err != nil {
		return nil, diagnostic.At("session", "lock connection", err)
	}
	return nil, &core.Error{Code: core.VersionConflict, Current: c}
}
