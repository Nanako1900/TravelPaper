package feedback

import (
	"context"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/jackc/pgx/v5"
)

func (f entry) closes() time.Time {
	switch f.status {
	case "asking":
		return f.since.Add(14 * 24 * time.Hour)
	case "declined", "released":
		return f.since.Add(30 * 24 * time.Hour)
	}
	return time.Time{}
}
func (f entry) due(now time.Time) bool { at := f.closes(); return !at.IsZero() && !at.After(now) }

func (tx transaction) closeDue(ctx context.Context, f *entry) error {
	if !f.due(tx.now) {
		return nil
	}
	before := f.status
	closeTx := tx
	closeTx.now = f.closes()
	f.status = "closed"
	f.parent = nil
	if err := closeTx.save(ctx, f, event{actor: "system", kind: "transition", from: before}); err != nil {
		return err
	}
	return tx.propagate(ctx, *f, false)
}

// Delete erases the body, events, replies, draft and image in one transaction.
func (s Service) Delete(ctx context.Context, scope Scope, id string) error {
	if scope.Processor {
		return &core.Error{Code: core.Unauthenticated}
	}
	return s.run(ctx, true, func(tx transaction) error {
		f, err := tx.get(ctx, id, scope)
		if err != nil {
			return err
		}
		return tx.remove(ctx, f.id, tx.now)
	})
}

func (tx transaction) remove(ctx context.Context, id string, when time.Time) error {
	if err := tx.propagate(ctx, entry{id: id}, true); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE tp_feedback_keys SET feedback_id=NULL,request_hash=NULL WHERE feedback_id=$1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM tp_feedback WHERE id=$1`, id); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO tp_feedback_withdrawn(id,withdrawn_at) VALUES ($1,$2)`, id, when)
	return err
}

// Cleanup holds the write lock for at most one batch and can resume after interruption.
func (s Service) Cleanup(ctx context.Context) error {
	for {
		var more bool
		err := s.run(ctx, true, func(tx transaction) error {
			n, err := tx.sweep(ctx)
			if err != nil {
				return err
			}
			if n == 100 {
				more = true
				return nil
			}
			if _, err = tx.Exec(ctx, `DELETE FROM tp_feedback_keys WHERE expires_at<=$1`, tx.now); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `DELETE FROM tp_feedback_rate WHERE accepted_at<=$1`, tx.now.Add(-24*time.Hour)); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `DELETE FROM tp_feedback_withdrawn WHERE withdrawn_at<=$1`, tx.now.Add(-30*24*time.Hour))
			return err
		})
		if err != nil || !more {
			return err
		}
	}
}

func (tx transaction) sweep(ctx context.Context) (int, error) {
	rows, err := tx.Query(ctx, `SELECT f.id::text,`+deadline+` FROM tp_feedback f WHERE `+deadline+`<=$1
 OR (status='asking' AND status_at<=$2) OR (status IN ('declined','released') AND status_at<=$3)
 ORDER BY f.id LIMIT 100`, tx.now, tx.now.Add(-14*24*time.Hour), tx.now.Add(-30*24*time.Hour))
	if err != nil {
		return 0, err
	}
	type candidate struct {
		ID       string
		Deadline time.Time
	}
	batch, err := pgx.CollectRows(rows, pgx.RowToStructByPos[candidate])
	if err != nil {
		return 0, err
	}
	for _, item := range batch {
		if !item.Deadline.After(tx.now) {
			err = tx.remove(ctx, item.ID, item.Deadline)
		} else {
			var f entry
			f, err = tx.get(ctx, item.ID, Scope{Processor: true})
			if err == nil {
				err = tx.closeDue(ctx, &f)
			}
		}
		if err != nil {
			return 0, err
		}
	}
	return len(batch), nil
}
