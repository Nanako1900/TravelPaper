package storage

import (
	"context"
	"errors"
	"regexp"

	"github.com/jackc/pgx/v5"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

var shareDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ShareBook locates the candidate book. The reader rechecks the share and its
// expiry in the same transaction that supplies the public content.
func (r *repository) ShareBook(ctx context.Context, digest string) (state.ShareLink, error) {
	if !shareDigest.MatchString(digest) {
		return state.ShareLink{}, &core.Error{Code: core.NotFound}
	}
	var link state.ShareLink
	err := r.pool.QueryRow(ctx, `SELECT s.book_id::text,s.data,statement_timestamp()
		FROM tp_shares s JOIN tp_books b USING (book_id)
		WHERE s.data->>'_digest' = $1 AND s.data->'enabled' = 'true'::jsonb
		AND s.kind = 'share' AND s.entity_key = s.book_id::text
		AND s.private_to IS NULL AND b.private_to IS NULL
		AND s.deleted_at IS NULL AND b.deleted_at IS NULL`, digest).Scan(&link.BookID, &link.Grant, &link.AsOf)
	if errors.Is(err, pgx.ErrNoRows) {
		return state.ShareLink{}, &core.Error{Code: core.NotFound}
	}
	return link, diagnostic.At("storage", "resolve share", err)
}
