package storage

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

func activeAccount(m *core.Record) string {
	if m == nil || m.DeletedAt != nil || m.Data.String("status") != "active" {
		return ""
	}
	return m.Data.String("_user_id")
}

// Clear on both departure and entry. The latter also covers memberships that
// ended before this rule, including recovery by the last departing member.
func changedMemberships(ops []state.Operation) []string {
	var users []string
	for i := range ops {
		op := &ops[i]
		if op.After.Kind == "book" && op.Before == nil {
			return nil // A new book can be granted to its creating AI.
		}
		if op.After.Kind != "member" {
			continue
		}
		before, after := activeAccount(op.Before), activeAccount(&op.After)
		if before == after {
			continue
		}
		if before != "" {
			users = append(users, before)
		}
		if after != "" {
			users = append(users, after)
		}
	}
	return users
}

func clearMembershipGrants(ctx context.Context, tx pgx.Tx, bookID string, ops []state.Operation) error {
	users := changedMemberships(ops)
	if len(users) == 0 {
		return nil
	}
	// Exchange deletes a code and inserts a connection atomically. Lock codes
	// first, then take a fresh READ COMMITTED snapshot for any exchange that
	// won the race. Normalize legacy read-only grants on update (migration 0012).
	const trim = `SET book_ids = array_remove(book_ids, $2::uuid),
		can_create_books = (access = 'write' AND can_create_books)`
	const selected = ` WHERE user_id = ANY($1::text[]::uuid[]) AND $2::uuid = ANY(book_ids)`
	if _, err := tx.Exec(ctx, "UPDATE tp_oauth_codes "+trim+selected, users, bookID); err != nil {
		return diagnostic.At("storage", "remove book from authorization codes", err)
	}
	_, err := tx.Exec(ctx, "UPDATE tp_ai_connections "+trim+`,
		version = version + 1, updated_at = clock_timestamp()`+selected, users, bookID)
	return diagnostic.At("storage", "remove book from AI connections", err)
}
