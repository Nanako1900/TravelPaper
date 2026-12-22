// Package storage persists a book and its change history in one transaction.
package storage

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/capacity"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

type repository struct {
	pool   *pgxpool.Pool
	quotas capacity.Quotas
}

// Repository reserves file objects in the same database used by book writes.
type Repository interface {
	state.Repository
	object.Registry
}

// New binds the engine to PostgreSQL without exposing the transaction to handlers.
func New(pool *pgxpool.Pool) Repository {
	return NewWithQuotas(pool, capacity.Quotas{})
}

// NewWithQuotas shares upload accounting across albums and attachments.
func NewWithQuotas(pool *pgxpool.Pool, quotas capacity.Quotas) Repository {
	return &repository{pool: pool, quotas: quotas}
}

func (r *repository) Run(ctx context.Context, scope state.Scope, fn func(*state.Image) (*state.Delta, error)) error {
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	if scope.Write {
		// The lock statement itself takes a snapshot. Writers must see the
		// preceding commit in the next statement, after any wait for the lock.
		opts = pgx.TxOptions{IsoLevel: pgx.ReadCommitted, AccessMode: pgx.ReadWrite}
	}
	tx, err := r.pool.BeginTx(ctx, opts)
	if err != nil {
		return diagnostic.At("storage", "begin book transaction", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if scope.Write {
		if err = lockWrite(ctx, tx, scope); err != nil {
			return err
		}
	}
	if scope.AlbumID != "" {
		var live bool
		err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM album_photos WHERE book_id=$1 AND id=$2 AND state='ready' AND preview='ready')", scope.BookID, scope.AlbumID).Scan(&live)
		if err != nil {
			return err
		}
		if !live {
			return &core.Error{Code: core.NotFound}
		}
	}
	if scope.Clock != nil {
		scope.Now = scope.Clock()
	}
	img, err := load(ctx, tx, scope)
	if err != nil {
		return err
	}
	img.AsOf = scope.Now
	delta, err := fn(img)
	if err != nil || delta == nil {
		// A conflict, object retry or cached receipt can carry book data
		// without reaching save. Check the live grant without applying any
		// part of a failed delta, including a proposed scope extension.
		if recheckGrant(scope, err) {
			if denied := checkGrant(ctx, tx, scope, &state.Delta{}); denied != nil {
				return denied
			}
		}
		if err != nil {
			return diagnostic.At("storage", "evaluate changes", err)
		}
		return diagnostic.At("storage", "finish read", ctx.Err())
	}
	if !scope.Write {
		return diagnostic.At("storage", "validate transaction", errors.New("write in read transaction"))
	}
	if delta.UploadBytes > 0 {
		if err = admitUpload(ctx, tx, r.quotas, scope.UserID, delta.UploadBytes); err != nil {
			return err
		}
	}
	if err = save(ctx, tx, scope, delta); err != nil {
		return err
	}
	return diagnostic.At("storage", "commit book transaction", tx.Commit(ctx))
}

func recheckGrant(s state.Scope, err error) bool {
	if !s.Write || s.Grant == nil {
		return false
	}
	if err == nil {
		// Creation retries have a fresh random book ID and check the
		// original membership separately. They consume no new book slot.
		return s.Replay != nil && !s.Grant.Creating
	}
	// Preserve access denials from the engine, in particular a hidden
	// book's 404 and the human-only decision on a pending book.
	if p, ok := errors.AsType[*core.Error](err); ok && p.Current == nil {
		switch p.Code {
		case core.NotFound, core.Unauthenticated, core.Forbidden, core.HumanOnly:
			return false
		}
	}
	return true
}

func lockWrite(ctx context.Context, tx pgx.Tx, s state.Scope) error {
	if f := s.Replay; f != nil {
		// One key can be reused against a different book, or a new book with
		// a fresh ID. The key lock must therefore precede the book lock.
		_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(
			'tp-replay:' || encode($1, 'hex') || encode($2, 'hex'), 0))`, f.Actor[:], f.Key[:])
		if err != nil {
			return diagnostic.At("storage", "lock replay", err)
		}
	}
	return lockBook(ctx, tx, s.BookID)
}

func lockBook(ctx context.Context, tx pgx.Tx, bookID string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('tp-book:' || $1::text, 0))`, bookID)
	return diagnostic.At("storage", "lock book", err)
}

// The book and member must agree on who left last. The transaction's
// sampled time determines whether a recovery can still be attempted.
const lastDeparture = `(m.data->>'status' = 'left' AND b.deleted_at IS NOT NULL
	AND m.entity_key = b.data->>'_recover_member_id'
	AND m.entity_key = b.updated_by_member_id::text)`

func checkMember(ctx context.Context, tx pgx.Tx, s state.Scope) error {
	var active bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM tp_members WHERE book_id = $1 AND deleted_at IS NULL
		AND data->>'status' = 'active' AND data->>'_user_id' = $2
	)`, s.BookID, s.UserID).Scan(&active)
	if err != nil {
		return diagnostic.At("storage", "check membership", err)
	}
	if !active && s.Recovery {
		err = tx.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM tp_members m JOIN tp_books b USING (book_id)
			WHERE m.book_id = $1 AND m.deleted_at IS NULL AND m.data->>'_user_id' = $2
			AND b.deleted_at > $3::timestamptz - interval '168 hours' AND `+lastDeparture+`
		)`, s.BookID, s.UserID, s.Now).Scan(&active)
		if err != nil {
			return diagnostic.At("storage", "check departure recovery", err)
		}
	}
	if w := s.Withdrawal; !active && w != nil && s.Write {
		// Do not load a book merely because someone was once a member.
		// The engine checks the full operation and its current version.
		err = tx.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM tp_members m JOIN tp_books b USING (book_id)
			JOIN tp_transfers t ON t.book_id = m.book_id AND t.data->>'from_member_id' = m.entity_key
			JOIN tp_change_sets g ON g.book_id = m.book_id AND g.member_id::text = m.entity_key
			JOIN tp_operations o ON o.change_set_id = g.id AND o.entity_key = t.entity_key
			WHERE m.book_id = $1 AND m.data->>'_user_id' = $2 AND g.user_id::text = $2
			AND m.deleted_at IS NULL AND m.data->>'status' = 'left' AND b.deleted_at IS NULL
			AND b.data->>'archived' IS DISTINCT FROM 'true'
			AND t.deleted_at IS NULL AND t.private_to IS NULL AND t.data->>'status' = 'sent'
			AND o.kind = 'transfer' AND o.action = 'create' AND o.after_version = 1
			AND ((t.entity_key = $3 AND t.version = $4) OR g.id::text = $5)
		)`, s.BookID, s.UserID, w.TransferID, w.Version, w.GroupID).Scan(&active)
		if err != nil {
			return diagnostic.At("storage", "check departing payer", err)
		}
	}
	if !active {
		if s.OpeningID != "" {
			return checkOpening(ctx, tx, s)
		}
		return &core.Error{Code: core.NotFound}
	}
	return nil
}

func (r *repository) BookIDs(ctx context.Context, user string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT b.book_id::text
		FROM tp_members m JOIN tp_books b USING (book_id)
		WHERE m.data->>'_user_id' = $1 AND m.data->>'_user_id' <> ''
		AND (m.data->>'status' = 'active' OR `+lastDeparture+`) AND m.deleted_at IS NULL
		AND (b.deleted_at IS NULL OR b.deleted_at > now() - interval '168 hours')
		ORDER BY b.updated_at DESC, b.book_id DESC`, user)
	if err != nil {
		return nil, diagnostic.At("storage", "list books", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return ids, diagnostic.At("storage", "read book identifiers", err)
}

func (r *repository) InviteBook(ctx context.Context, digest string) (string, error) {
	var bookID string
	err := r.pool.QueryRow(ctx, `SELECT i.book_id::text
		FROM tp_invites i JOIN tp_books b USING (book_id)
		WHERE i.data->>'_digest' = $1 AND i.data->>'enabled' = 'true'
		AND i.deleted_at IS NULL AND b.deleted_at IS NULL`, digest).Scan(&bookID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", &core.Error{Code: core.NotFound}
	}
	return bookID, diagnostic.At("storage", "resolve invitation", err)
}
