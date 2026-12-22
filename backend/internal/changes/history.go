package changes

import (
	"context"
	"errors"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/journal"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// ReadHistory loads the book and its history in the same authorized snapshot.
func (e *Engine) ReadHistory(ctx context.Context, actor core.Actor, book string, fn func(*View) error) error {
	return e.read(ctx, actor, book, Policy{History: true}, fn)
}

func (v *View) journal() journal.View {
	return journal.View{Image: v.image, Actor: v.Actor, BookID: v.BookID, Now: v.Now}
}

// ListChanges reads only this reader's page of operation previews. Both
// the SQL projection and the in-memory repository use journal's visibility,
// ordering and cursor checks.
func (e *Engine) ListChanges(ctx context.Context, actor core.Actor, book, cursor string, limit int, status string) (core.Data, error) {
	plan := state.ReadPlan{Activity: &state.Activity{Cursor: cursor, Limit: limit, Status: status}}
	var body core.Data
	err := e.read(ctx, actor, book, Policy{readPlan: plan}, func(v *View) error {
		var err error
		body, err = v.Changes(cursor, limit, status)
		return err
	})
	return body, err
}

// ReadTrash authorizes on the same snapshot as the deletion headers.
func (e *Engine) ReadTrash(ctx context.Context, actor core.Actor, book string, fn func(*View) error) error {
	return e.read(ctx, actor, book, Policy{readPlan: state.ReadPlan{Trash: true}}, fn)
}

// Changes returns a visible page. Use within ReadHistory.
func (v *View) Changes(cursor string, limit int, status string) (core.Data, error) {
	j := v.journal()
	j.Status = status
	return j.List(cursor, limit)
}

// Change returns a complete group, after per-operation visibility checks.
func (v *View) Change(id string) (core.Data, error) { j := v.journal(); return j.Detail(id) }

// ComparisonGroup returns the reader's compact attribution for a comparison
// entry, or nil for a missing or hidden group. Use within ReadSnapshots.
func (v *View) ComparisonGroup(id string) core.Data { return v.journal().Comparison(id) }

// AmbiguousVersion reports whether a different live entity previously
// occupied the same natural key with this exact version. History outlives
// the trash deadline. Used by PUT handlers registered with Policy.History.
func (v *View) AmbiguousVersion(row core.Record, fields ...string) bool {
	for _, g := range v.image.Groups {
		for _, op := range g.Ops {
			r := op.After
			if r.Kind != row.Kind || r.ID == row.ID || r.Version != row.Version || r.DeletedAt != nil || !v.visible(r) {
				continue
			}
			if !slices.ContainsFunc(fields, func(k string) bool { return r.Data.String(k) != row.Data.String(k) }) {
				return true
			}
		}
	}
	return false
}

// Trash returns the visible unexpired deletion records.
func (v *View) Trash(cursor string, limit int) (core.Data, error) {
	j := v.journal()
	return j.Trash(cursor, limit)
}

// Purge physically expires only data already past its recovery deadline.
func (e *Engine) Purge(ctx context.Context) (int64, error) { return e.db.Purge(ctx, e.timeNow()) }

func (ed *Editor) trashFor(r core.Record) (state.Trash, bool) {
	for _, t := range ed.image.Trash {
		if t.Key == r.Key && t.Version == r.Version && t.BookID == ed.BookID && ed.Now.Before(t.ExpiresAt) {
			return t, true
		}
	}
	return state.Trash{}, false
}

func (ed *Editor) removeTrash(id string) {
	delete(ed.image.Trash, id)
	idx := slices.IndexFunc(ed.delta.AddTrash, func(t state.Trash) bool { return t.ID == id })
	if idx >= 0 {
		ed.delta.AddTrash = slices.Delete(ed.delta.AddTrash, idx, idx+1)
	} else {
		ed.delta.RemoveTrash = append(ed.delta.RemoveTrash, id)
	}
}

func recoverTrash(ed *Editor, cmd Command) (Result, error) {
	if len(cmd.Input) != 0 {
		return Result{}, core.Invalid("body")
	}
	t, ok := ed.image.Trash[cmd.Target]
	if !ok {
		for _, r := range ed.image.Records {
			if r.DeletedAt == nil && ed.visible(r) && r.Data.String("_restored_from") == cmd.Target && cmd.Target != "" {
				return Result{}, core.Rule("already_exists")
			}
		}
		return Result{}, &core.Error{Code: core.NotFound}
	}
	current, ok := ed.image.Records[t.Key]
	if !ok || !ed.visible(current) || !journal.TrashKind(t.Key.Kind) || t.BookID != ed.BookID || !ed.Now.Before(t.ExpiresAt) {
		return Result{}, &core.Error{Code: core.NotFound}
	}
	if current.DeletedAt == nil {
		return Result{}, core.Rule("already_exists")
	}
	if t.Version != current.Version {
		return Result{}, &core.Error{Code: core.NotFound}
	}
	next := current
	next.DeletedAt = nil
	restored, err := ed.historical(&current, next, "create")
	if err != nil {
		return Result{}, err
	}
	return Result{Body: ed.Render(restored)}, nil
}

// Historical operations must not resurrect expired rows or bypass approval,
// identity or invitation checks. The operation's public action can differ
// from the presence of a before image, as in restoring a tombstone.
func (ed *Editor) historical(current *core.Record, next core.Record, action string) (core.Record, error) {
	return ed.historicalAt(ed.View, current, next, action)
}

func (ed *Editor) historicalAt(check *View, current *core.Record, next core.Record, action string) (core.Record, error) {
	// A preceding operation in this same group may have re-archived the book.
	if ed.Book().Data.Bool("archived") {
		return core.Record{}, &core.Error{Code: core.BookArchived}
	}
	if !ed.visible(next) || current != nil && (!ed.visible(*current) || current.Key != next.Key) {
		return core.Record{}, &core.Error{Code: core.NotFound}
	}
	if next.DeletedAt != nil && isFileTarget(next.Kind) && len(ed.Attached(next.Key)) != 0 {
		// A new upload after the selected operation must survive. Only a
		// replay that also removed the dependents may remove their target.
		return core.Record{}, &core.Error{Code: core.NotFound}
	}
	guard := ed.engine.guards[next.Kind]
	// Replaying a previous credential could reactivate a revoked link.
	if next.Kind == "invite" || next.Kind == "share" || guard == nil && (next.Kind == "book" || next.Kind == "member") {
		return core.Record{}, &core.Error{Code: core.Forbidden}
	}
	var trashID string
	if current != nil && current.DeletedAt != nil && journal.TrashKind(current.Kind) {
		t, valid := ed.trashFor(*current)
		if !valid && (!ed.fromSnapshot || current.Kind == "attachment") {
			return core.Record{}, &core.Error{Code: core.NotFound}
		}
		if valid {
			trashID = t.ID
			next.Data = core.Clone(next.Data)
			next.Data["_restored_from"] = trashID
		}
	}
	if guard != nil {
		if err := guard(check, core.Clone(current), core.Clone(next)); err != nil {
			return core.Record{}, err
		}
	}
	out, err := ed.record(current, next, action)
	if err == nil && trashID != "" {
		ed.removeTrash(trashID)
	}
	return out, err
}

func skipConflict(err error) bool {
	domain, ok := errors.AsType[*core.Error](err)
	if !ok {
		return false
	}
	switch domain.Code {
	case core.VersionConflict, core.NotFound, core.Forbidden, core.NeedsSecondApproval, core.HumanOnly, core.BookArchived:
		return true
	case core.RuleViolation:
		return domain.Rule != "change_set_not_appendable"
	}
	return false
}
