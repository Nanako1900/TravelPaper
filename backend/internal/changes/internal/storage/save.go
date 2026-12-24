package storage

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

// pgx can fail while preparing a batch, before the first result. Batch
// consecutive statements of one type so even preparation errors identify
// the failing step. Repeated edits of one record stay in the given order.
type writes struct{ batches []batch }

type batch struct {
	step    string
	queries pgx.Batch
}

func (w *writes) add(step, query string, args ...any) {
	n := len(w.batches)
	if n == 0 || w.batches[n-1].step != step {
		w.batches = append(w.batches, batch{step: step})
	}
	w.batches[len(w.batches)-1].queries.Queue(query, args...)
}

func (w writes) flush(ctx context.Context, tx pgx.Tx) error {
	for i := range w.batches {
		b := &w.batches[i]
		if err := b.execute(ctx, tx); err != nil {
			return diagnostic.At("storage", b.step, err)
		}
	}
	return nil
}

func (b *batch) execute(ctx context.Context, tx pgx.Tx) error {
	results := tx.SendBatch(ctx, &b.queries)
	defer func() { _ = results.Close() }()
	for range b.queries.Len() {
		tag, err := results.Exec()
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errors.New("expected exactly one row")
		}
	}
	return results.Close()
}

func save(ctx context.Context, tx pgx.Tx, s state.Scope, d *state.Delta) error {
	if err := checkGrant(ctx, tx, s, d); err != nil {
		return err
	}
	var w writes
	for _, r := range d.Records {
		if r.BookID != s.BookID {
			return diagnostic.At("storage", "validate entity", errors.New("wrong book"))
		}
		w.record(r, d.Recreate[r.Key] == r.Version)
		if r.Kind == "item" && r.DeletedAt != nil {
			if err := detachAlbum(ctx, tx, r.BookID, r.ID, r.By, r.UpdatedAt); err != nil {
				return diagnostic.At("storage", "detach album photos", err)
			}
		}
	}
	for _, g := range d.Groups {
		if g.BookID != s.BookID {
			return diagnostic.At("storage", "validate change set", errors.New("wrong book"))
		}
		w.group(g)
	}
	if err := w.files(s.BookID, d); err != nil {
		return diagnostic.At("storage", "validate attachment", err)
	}
	if err := w.snapshots(s.BookID, d); err != nil {
		return diagnostic.At("storage", "validate snapshot", err)
	}
	for _, op := range d.Ops {
		if op.After.BookID != s.BookID || op.Before != nil && op.Before.BookID != s.BookID {
			return diagnostic.At("storage", "validate operation", errors.New("wrong book"))
		}
		w.operation(op)
	}
	for from, to := range d.Reversed {
		w.add("append reversal", reversalSQL, s.BookID, from, to)
	}
	for _, t := range d.AddTrash {
		if t.BookID != s.BookID {
			return diagnostic.At("storage", "validate trash", errors.New("wrong book"))
		}
		w.add("add trash", trashInsertSQL, t.ID, t.BookID, t.Key.Kind, t.Key.ID, t.Version, t.MemberID, t.DeletedAt, t.ExpiresAt)
	}
	for _, id := range d.RemoveTrash {
		w.add("remove trash", `DELETE FROM tp_trash WHERE book_id = $1 AND id = $2`, s.BookID, id)
	}
	if m := d.Memo; m != nil {
		f := s.Replay
		if f == nil || m.Request != f.Request {
			return diagnostic.At("storage", "validate replay", errors.New("missing or mismatched request digest"))
		}
		w.add("save replay", memoSQL, f.Actor[:], f.Key[:], m.Request[:], m.Status, m.Body, m.GroupID, s.Now, s.Now.Add(24*time.Hour), m.MemberID)
	}
	if err := w.flush(ctx, tx); err != nil {
		return err
	}
	return clearMembershipGrants(ctx, tx, s.BookID, d.Ops)
}

func (w *writes) record(r core.Record, recreate bool) {
	if r.Version == 1 || recreate {
		w.add("insert entity", `INSERT INTO tp_entities
			(book_id, kind, entity_key, version, data, created_at, updated_at, updated_by_member_id, private_to, deleted_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, nullif($9, '')::uuid, $10)`,
			r.BookID, r.Kind, r.ID, r.Version, r.Data, r.CreatedAt, r.UpdatedAt, r.By, r.PrivateTo, r.DeletedAt)
		return
	}
	w.add("update entity", `UPDATE tp_entities SET version = $4, data = $5,
		updated_at = $6, updated_by_member_id = $7, private_to = nullif($8, '')::uuid, deleted_at = $9
		WHERE book_id = $1 AND kind = $2 AND entity_key = $3 AND version = $4 - 1`,
		r.BookID, r.Kind, r.ID, r.Version, r.Data, r.UpdatedAt, r.By, r.PrivateTo, r.DeletedAt)
}

func (w *writes) group(g *state.Group) {
	w.add("save change set", `INSERT INTO tp_change_sets AS old
		(id, book_id, user_id, member_id, via, ai_connection_id, client_name, summary, status, created_at, updated_at, pending, closed)
		VALUES ($1, $2, $3, $4, $5, nullif($6, '')::uuid, nullif($7, ''), $8, $9, $10, $11, $12, $13)
		ON CONFLICT (id) DO UPDATE SET summary = excluded.summary, status = excluded.status,
		updated_at = excluded.updated_at, pending = excluded.pending, closed = excluded.closed
		WHERE old.book_id = excluded.book_id AND old.user_id = excluded.user_id
		AND old.member_id = excluded.member_id AND old.via = excluded.via
		AND old.ai_connection_id IS NOT DISTINCT FROM excluded.ai_connection_id`,
		g.ID, g.BookID, g.UserID, g.MemberID, g.Via, g.ConnectionID, g.ClientName, g.Summary,
		g.Status, g.CreatedAt, g.UpdatedAt, g.Pending, g.Closed)
}

func (w *writes) operation(op state.Operation) {
	var beforeVersion int64
	if op.Before != nil {
		beforeVersion = op.Before.Version
	}
	w.add("append operation", `INSERT INTO tp_operations
		(id, change_set_id, seq, kind, entity_key, action, before_data, after_data, before_version, after_version, fields)
		SELECT $1, g.id, $3, $4, $5, $6, $7, $8, $9, $10, coalesce($11, '[]'::jsonb)
		FROM tp_change_sets g WHERE g.id = $2 AND g.book_id = $12`, op.ID, op.GroupID, op.Seq, op.After.Kind,
		op.After.ID, op.Action, op.Before, op.After, beforeVersion, op.After.Version, op.Fields, op.After.BookID)
}

const reversalSQL = `INSERT INTO tp_reversals (original_op_id, inverse_op_id)
	SELECT a.id, b.id FROM tp_operations a
	JOIN tp_change_sets ga ON ga.id = a.change_set_id
	JOIN tp_change_sets gb ON gb.book_id = ga.book_id
	JOIN tp_operations b ON b.change_set_id = gb.id
	WHERE ga.book_id = $1 AND a.id = $2 AND b.id = $3`

const trashInsertSQL = `INSERT INTO tp_trash
	(id, book_id, kind, entity_key, deleted_version, deleted_by_member_id, deleted_at, expires_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

// Never replace a live response, even if a buggy caller sends a second delta.
const memoSQL = `INSERT INTO tp_idempotency_keys AS old
	(actor_scope, key_hash, request_hash, response_status, response_body, change_set_id, created_at, expires_at, member_id)
	VALUES ($1, $2, $3, $4, $5, nullif($6, '')::uuid, $7, $8, nullif($9, '')::uuid)
	ON CONFLICT (actor_scope, key_hash) DO UPDATE SET request_hash = excluded.request_hash,
	response_status = excluded.response_status, response_body = excluded.response_body,
	change_set_id = excluded.change_set_id, created_at = excluded.created_at, expires_at = excluded.expires_at,
	member_id = excluded.member_id
	WHERE old.expires_at <= excluded.created_at`
