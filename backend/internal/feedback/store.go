// Package feedback owns the site-level inbox. It has no access to book commands.
package feedback

import (
	"context"
	"errors"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Service is wired at startup, separately from the book engine.
type Service struct{ pool *pgxpool.Pool }

// New builds a PostgreSQL-backed service.
func New(pool *pgxpool.Pool) Service { return Service{pool} }

// Scope is built only from authenticated credentials, never from JSON.
type Scope struct {
	User      string
	Owner     bool
	Processor bool
}

func (s Scope) actor() string {
	if s.Owner {
		return "owner"
	}
	if s.Processor {
		return "processor"
	}
	return "submitter"
}

func (s Scope) filter() *string {
	if s.Owner || s.Processor {
		return nil
	}
	return &s.User
}

type transaction struct {
	pgx.Tx
	now time.Time
}

// Serialize short writes, including quotas, link changes and maintenance, in
// one lock order across replicas. Decoding and file I/O stay outside the lock.
// Reads use a single snapshot for the record and its timeline.
func (s Service) run(ctx context.Context, write bool, fn func(transaction) error) error {
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	if write {
		opts = pgx.TxOptions{}
	}
	err := pgx.BeginTxFunc(ctx, s.pool, opts, func(tx pgx.Tx) error {
		if write {
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(20261224,20)`); err != nil {
				return err
			}
		}
		var now time.Time
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
			return err
		}
		return fn(transaction{tx, now.UTC()})
	})
	return diagnostic.At("feedback", "process feedback transaction", err)
}

var missing = &core.Error{Code: core.NotFound}

type entry struct {
	id, status, name                      string
	created, updated, since               time.Time
	version                               int64
	unread                                *int64
	exchanges                             int
	screenshot, reopened, priority        bool
	payload                               core.Data
	decision, task, draft, parent, commit *string
	build                                 *int
}

// A stopped worker cannot extend retention. Timed-out conversations expire
// relative to their effective close date even if no sweep ran at that time.
const deadline = `(CASE f.status
 WHEN 'closed' THEN f.status_at + interval '2160 hours'
 WHEN 'asking' THEN f.status_at + interval '2496 hours'
 WHEN 'released' THEN f.status_at + interval '2880 hours'
 WHEN 'declined' THEN f.status_at + interval '2880 hours'
 ELSE f.updated_at + interval '4320 hours' END)`

const columns = `SELECT f.id::text,f.created_at,f.updated_at,f.status_at,f.version,
 f.status,f.payload,f.unread_since,f.exchanges,f.reopened,f.priority,
 f.decision,f.task_id,f.draft,f.duplicate_of::text,f.fixed_in_build,f.fixed_in_commit,
 EXISTS (SELECT 1 FROM tp_feedback_images WHERE feedback_id=f.id),u.display_name
 FROM tp_feedback f JOIN tp_users u ON u.id=f.user_id `

func scan(row pgx.Row) (entry, error) {
	var f entry
	var payload []byte
	err := row.Scan(&f.id, &f.created, &f.updated, &f.since, &f.version, &f.status, &payload,
		&f.unread, &f.exchanges, &f.reopened, &f.priority, &f.decision, &f.task, &f.draft, &f.parent,
		&f.build, &f.commit, &f.screenshot, &f.name)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, missing
	}
	if err != nil {
		return f, err
	}
	return f, core.Decode(payload, &f.payload)
}

func (tx transaction) get(ctx context.Context, id string, scope Scope) (entry, error) {
	return scan(tx.QueryRow(ctx, columns+`WHERE f.id=$1 AND ($2::uuid IS NULL OR f.user_id=$2) AND `+deadline+`>$3`, id, scope.filter(), tx.now))
}

type event struct {
	actor, kind, from string
	phrase, text      string
	private           bool
}

func (tx transaction) record(ctx context.Context, f *entry, e event) error {
	var seq int64
	err := tx.QueryRow(ctx, `INSERT INTO tp_feedback_events
 (feedback_id,occurred_at,actor,kind,old_status,new_status,visible)
 VALUES ($1,$2,$3,$4,NULLIF($5,''),$6,$7) RETURNING seq`,
		f.id, tx.now, e.actor, e.kind, e.from, f.status, !e.private).Scan(&seq)
	if err == nil && (e.text != "" || e.phrase != "") {
		_, err = tx.Exec(ctx, `INSERT INTO tp_feedback_replies(feedback_id,seq,phrase,body)
  VALUES ($1,$2,NULLIF($3,''),NULLIF($4,''))`, f.id, seq, e.phrase, e.text)
	}
	return err
}

func (tx transaction) save(ctx context.Context, f *entry, e event) error {
	f.version++
	if !e.private {
		f.updated = tx.now
		if e.actor == "submitter" {
			f.unread = nil
		} else {
			v := f.version
			f.unread = &v
		}
	}
	if e.from != f.status {
		f.since = tx.now
		f.draft = nil
		f.priority = e.kind == "still_broken"
		if f.status != "released" {
			f.build = nil
			f.commit = nil
		}
		f.decision = nil
	}
	_, err := tx.Exec(ctx, `UPDATE tp_feedback SET version=$2, status=$3, status_at=$4, updated_at=$5,
 unread_since=$6, exchanges=$7, reopened=$8, priority=$9, decision=$10, task_id=$11, draft=$12,
 duplicate_of=$13,fixed_in_build=$14,fixed_in_commit=$15 WHERE id=$1`,
		f.id, f.version, f.status, f.since, f.updated, f.unread, f.exchanges, f.reopened, f.priority,
		f.decision, f.task, f.draft, f.parent, f.build, f.commit)
	if err != nil {
		return err
	}
	return tx.record(ctx, f, e)
}

// Seen only acknowledges progress the submitter actually saw.
func (s Service) Seen(ctx context.Context, user, id string, version int64) error {
	return s.run(ctx, true, func(tx transaction) error {
		f, err := tx.get(ctx, id, Scope{User: user})
		if err != nil {
			return err
		}
		if version > f.version {
			return core.Invalid("version")
		}
		if f.unread == nil || *f.unread > version {
			return nil
		}
		if _, err = tx.Exec(ctx, `UPDATE tp_feedback SET unread_since=NULL WHERE id=$1 AND user_id=$2`, id, user); err != nil {
			return err
		}
		return tx.record(ctx, &f, event{actor: "submitter", kind: "seen", from: f.status, private: true})
	})
}
