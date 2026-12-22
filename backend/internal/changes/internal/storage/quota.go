package storage

import (
	"context"

	"github.com/Nanako1900/TravelPaper/backend/internal/capacity"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/jackc/pgx/v5"
)

// Count each logical attachment even if the bytes are deduplicated. Charging
// only the first uploader would disclose a private copy via quota behavior.
// Bind to the original account, not today's holder of a member name. Pending
// creations become ordinary rows atomically at approval, never both at once.
const usageSQL = `WITH usage(user_id, bytes) AS (
	SELECT uploaded_by_user_id, size FROM album_photos
	UNION ALL
	SELECT coalesce(creator.user_id, a.private_to), (a.data->>'size')::bigint
	FROM tp_attachments a
	LEFT JOIN (
		SELECT g.user_id,g.book_id,o.entity_key
		FROM tp_operations o JOIN tp_change_sets g ON g.id=o.change_set_id
		WHERE o.kind='attachment' AND o.before_version=0
	) creator USING(book_id, entity_key)
	UNION ALL
	SELECT g.user_id, (op#>>'{After,data,size}')::bigint
	FROM tp_change_sets g CROSS JOIN LATERAL jsonb_array_elements(g.pending) op
	WHERE g.status='held' AND op->>'Before' IS NULL AND op#>>'{After,kind}'='attachment'
) SELECT coalesce(sum(bytes) FILTER (WHERE user_id=$1),0)::bigint,
	coalesce(sum(bytes),0)::bigint FROM usage`

// Take this lock after the book lock, only for uploads. A separate statement
// at READ COMMITTED sees reservations committed while this writer was waiting.
// No object transfer runs while either database lock is held.
func admitUpload(ctx context.Context, tx pgx.Tx, q capacity.Quotas, user string, size int64) error {
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('tp-upload-quota',0))"); err != nil {
		return diagnostic.At("storage", "lock upload quotas", err)
	}
	var account, site int64
	if err := tx.QueryRow(ctx, usageSQL, user).Scan(&account, &site); err != nil {
		return diagnostic.At("storage", "read upload quotas", err)
	}
	if !q.Allows(account, site, size) {
		return core.Rule("storage_quota_exceeded")
	}
	return nil
}
