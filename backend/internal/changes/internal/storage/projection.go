package storage

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

// Use the ordinary membership gate, authorization records, clock and read
// transaction. These projections never need a full final or its provenance.
func loadProjection(ctx context.Context, tx pgx.Tx, s state.Scope, img *state.Image) error {
	if err := loadRows(ctx, tx, s.BookID, img, recordsSQL+` AND e.kind IN ('book','member')`, readRecord); err != nil {
		return diagnostic.At("storage", "load book access", err)
	}
	switch {
	case s.ReadPlan.Trash:
		return loadTrash(ctx, tx, s, img)
	case s.ReadPlan.Attention:
		return loadAttention(ctx, tx, s, img)
	default:
		return loadActivity(ctx, tx, s, img)
	}
}

// Trash projects titles only. A tombstone must still be the same deletion,
// in this book, within retention and visible to this account.
const deletedTitlesSQL = `SELECT e.book_id::text, e.kind, e.entity_key, e.version,
	jsonb_build_object('title', e.data->'title', 'description', e.data->'description', 'filename', e.data->'filename'),
	e.created_at, e.updated_at, e.updated_by_member_id::text, coalesce(e.private_to::text,''), e.deleted_at, ''::text, NULL::text
	FROM tp_trash t JOIN tp_entities e USING(book_id, kind, entity_key)
	WHERE t.book_id=$1 AND e.version=t.deleted_version AND e.deleted_at=t.deleted_at
	AND t.deleted_at<=$2 AND t.expires_at>$2 AND (e.private_to IS NULL OR e.private_to=$3)`

func loadTrash(ctx context.Context, tx pgx.Tx, s state.Scope, img *state.Image) error {
	if err := loadRows(ctx, tx, s.BookID, img, deletedTitlesSQL, readRecord, s.Now, s.UserID); err != nil {
		return diagnostic.At("storage", "load deleted titles", err)
	}
	err := loadRows(ctx, tx, s.BookID, img, trashSQL+` AND deleted_at<=$2 AND expires_at>$2`, readTrash, s.Now)
	return diagnostic.At("storage", "load trash headers", err)
}

const alertRecordsSQL = recordsSQL + ` AND e.deleted_at IS NULL AND (
	(e.kind IN ('booking','item','expense','transfer') AND e.private_to IS NULL)
	OR (e.kind='attachment' AND e.private_to=$2 AND e.data->>'role'='inbox'))`

const alertGroupsSQL = `SELECT ` + groupColumns + `, NULL::text, NULL::jsonb` + groupTables + `
	WHERE g.book_id=$1 AND g.status='held' AND g.user_id=$2
	UNION ALL
	SELECT ` + groupColumns + `, NULL::text, NULL::jsonb` + groupTables + `
	WHERE g.book_id=$1 AND g.created_at>$3 AND s.kind='auto_restore' AND g.status<>'held'`

// Join on version, not group time. A write appended to an older group
// can supersede a newer group, or remove this reader from the split.
const expenseEditsSQL = `SELECT o.before_data, o.after_data
	FROM tp_expenses e JOIN tp_operations o ON o.entity_key=e.entity_key AND o.after_version=e.version
	JOIN tp_change_sets g ON g.id=o.change_set_id AND g.book_id=e.book_id
	WHERE e.book_id=$1 AND e.deleted_at IS NULL AND e.private_to IS NULL
	AND o.kind='expense' AND o.action='update' AND o.before_data IS NOT NULL
	AND o.before_data->>'private_to' IS NULL AND o.after_data->>'private_to' IS NULL`

func readExpenseEdit(row pgx.Row, img *state.Image) error {
	var before, after []byte
	if err := row.Scan(&before, &after); err != nil {
		return err
	}
	op := state.Operation{Action: "update"}
	if err := core.Decode(before, &op.Before); err != nil {
		return err
	}
	if err := core.Decode(after, &op.After); err != nil {
		return err
	}
	img.ExpenseEdits = append(img.ExpenseEdits, op)
	return nil
}

func loadAttention(ctx context.Context, tx pgx.Tx, s state.Scope, img *state.Image) error {
	book := img.Records[core.Key{Kind: "book", ID: s.BookID}]
	if book.DeletedAt != nil || book.Data.Bool("archived") {
		return nil
	}
	if err := loadRows(ctx, tx, s.BookID, img, alertRecordsSQL, readRecord, s.UserID); err != nil {
		return diagnostic.At("storage", "load reminder records", err)
	}
	if err := loadRows(ctx, tx, s.BookID, img, snapshotColumns+`NULL::jsonb`+latestFinal, readSnapshot); err != nil {
		return diagnostic.At("storage", "load final header", err)
	}
	since := s.Now.Add(-7 * 24 * time.Hour)
	if err := loadRows(ctx, tx, s.BookID, img, alertGroupsSQL, readGroup, s.UserID, since); err != nil {
		return diagnostic.At("storage", "load reminder groups", err)
	}
	if len(img.Groups) > 0 {
		ids := make([]string, 0, len(img.Groups))
		for id := range img.Groups {
			ids = append(ids, id)
		}
		if err := loadHeads(ctx, tx, s, img, ids); err != nil {
			return err
		}
	}
	img.ExpenseEdits = []state.Operation{}
	err := loadRows(ctx, tx, s.BookID, img, expenseEditsSQL, readExpenseEdit)
	return diagnostic.At("storage", "load current expense edits", err)
}
