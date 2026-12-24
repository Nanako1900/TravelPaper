package feedback

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"
)

var linkable = []string{"received", "asking", "planned", "fixing", "released"}

func (tx transaction) link(ctx context.Context, f *entry, id string, e *event) error {
	if id == "" {
		if f.parent == nil {
			return invalidLink
		}
		f.parent = nil
		e.kind = "unlink"
		return nil
	}
	if f.parent != nil || !slices.Contains(linkable, f.status) {
		return invalidLink
	}
	parent, err := tx.get(ctx, id, Scope{Processor: true})
	if errors.Is(err, missing) {
		return invalidLink
	}
	if err != nil {
		return err
	}
	if parent.parent != nil || parent.status == "closed" || parent.status == "declined" || parent.due(tx.now) ||
		parent.created.After(f.created) || parent.created.Equal(f.created) && parent.id >= f.id {
		return invalidLink
	}
	var chain bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM tp_feedback WHERE duplicate_of=$1)`, f.id).Scan(&chain); err != nil {
		return err
	}
	if chain {
		return invalidLink
	}
	f.parent = &id
	e.kind = "link"
	before := *f
	f.follow(parent)
	if f.status != before.status || !same(f.build, before.build) || !same(f.commit, before.commit) {
		// The operator creates the link. Only the system can jump directly
		// to a parent's progress. Both events belong to this one revision.
		if err = tx.record(ctx, &before, *e); err != nil {
			return err
		}
		e.actor, e.kind = "system", "follow"
	}
	return nil
}

// Only progress and release metadata are shared. Never copy a question,
// answer, task, decision, draft or text from another account.
func (f *entry) follow(parent entry) {
	switch parent.status {
	case "planned", "fixing":
		f.status = parent.status
	case "released":
		if parent.payload.String("platform") != f.payload.String("platform") {
			if f.status != "released" {
				f.status = "fixing"
			}
			return
		}
		f.status, f.commit, f.build = "released", parent.commit, parent.build
	}
}

func (tx transaction) propagate(ctx context.Context, parent entry, deleted bool) error {
	unlink := deleted || parent.status == "closed" || parent.status == "declined" || parent.status == "considering"
	if !unlink && !slices.Contains([]string{"planned", "fixing", "released"}, parent.status) {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT id::text FROM tp_feedback WHERE duplicate_of=$1 ORDER BY id`, parent.id)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err = tx.syncChild(ctx, parent, id, unlink, deleted); err != nil {
			return err
		}
	}
	return nil
}

func (tx transaction) syncChild(ctx context.Context, parent entry, id string, unlink, deleted bool) error {
	child, err := tx.get(ctx, id, Scope{Processor: true})
	if errors.Is(err, missing) {
		// An expired child must never be revived by a late parent update.
		_, err = tx.Exec(ctx, `UPDATE tp_feedback SET duplicate_of=NULL WHERE id=$1`, id)
		return err
	}
	if err != nil {
		return err
	}
	if child.due(tx.now) {
		return tx.closeDue(ctx, &child)
	}
	e := event{actor: "system", from: child.status, kind: "follow"}
	if unlink {
		child.parent = nil
		e.kind = "unlink"
		if !deleted && (parent.status == "considering" || parent.status == "declined") && (child.status == "planned" || child.status == "fixing") {
			child.status = "received"
		}
	} else {
		previous := child
		child.follow(parent)
		if child.status == previous.status && same(child.build, previous.build) && same(child.commit, previous.commit) {
			return nil
		}
	}
	return tx.save(ctx, &child, e)
}

func same[T comparable](a, b *T) bool { return a == b || a != nil && b != nil && *a == *b }
