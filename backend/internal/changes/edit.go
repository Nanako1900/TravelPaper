package changes

import (
	"errors"
	"io/fs"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/journal"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

const maxOperations = 10000

// Check finds a visible record and checks the version before validating edits.
func (ed *Editor) Check(kind, id string, expected *int64) (core.Record, error) {
	r, ok := ed.Get(kind, id)
	if !ok {
		return core.Record{}, &core.Error{Code: core.NotFound}
	}
	if expected == nil {
		return core.Record{}, core.Invalid("If-Match")
	}
	if r.Version != *expected {
		return core.Record{}, ed.Conflict(r)
	}
	return r, nil
}

// CheckCreate rejects client-selected IDs and versions for new resources.
func (c Command) CheckCreate(idField string) error {
	if c.Target != "" {
		return core.Invalid(idField)
	}
	if c.Version != nil {
		return core.Invalid("If-Match")
	}
	return nil
}

// CheckEdit is for resources whose projections validate the stored document.
// A failed projection must never result in a conflict with an empty "current".
func (ed *Editor) CheckEdit(c Command, kind, module, readStep string) (core.Record, error) {
	row, err := ed.Check(kind, c.Target, c.Version)
	if conflict, ok := errors.AsType[*core.Error](err); ok && conflict.Code == core.VersionConflict && core.Object(conflict.Current) == nil {
		return core.Record{}, diagnostic.At(module, readStep, fs.ErrInvalid)
	}
	return row, diagnostic.At(module, "check version", err)
}

// Remove handles bodyless DELETE commands after authorization and version checks.
func (ed *Editor) Remove(c Command, r core.Record, module, step string) (Result, error) {
	if len(c.Input) != 0 {
		return Result{}, core.Invalid("body")
	}
	if err := ed.Delete(r, c.Version); err != nil {
		return Result{}, diagnostic.At(module, step, err)
	}
	return Result{Status: 204}, nil
}

// Committed projects conflicts against the book as the caller will see
// it after rollback, including links, day counts and other derived values.
func (ed *Editor) Committed() *View {
	v := *ed.View
	v.image = ed.previous
	return &v
}

// Conflict never returns a record created inside a failed batch.
func (ed *Editor) Conflict(row core.Record) error {
	v := ed.Committed()
	current, ok := v.Get(row.Kind, row.ID)
	if !ok {
		return &core.Error{Code: core.NotFound}
	}
	return &core.Error{Code: core.VersionConflict, Current: v.Render(current)}
}

// Create allocates an ID if the handler has not already reserved one.
func (ed *Editor) Create(kind, id string, data core.Data, privateTo string) (core.Record, error) {
	if id == "" {
		id = core.NewID()
	}
	key := core.Key{Kind: kind, ID: id}
	if _, exists := ed.image.Records[key]; exists {
		return core.Record{}, core.Rule("already_exists")
	}
	if privateTo != "" && privateTo != ed.Actor.UserID {
		return core.Record{}, &core.Error{Code: core.Forbidden}
	}
	r := core.Record{Key: key, BookID: ed.BookID, Data: data, PrivateTo: privateTo, CreatedAt: ed.Now}
	return ed.record(nil, r, "create")
}

// Update replaces the complete data document. Metadata always comes from
// the original record in the transaction, never the caller's copy.
func (ed *Editor) Update(r core.Record, expected *int64, data core.Data) (core.Record, error) {
	return ed.replace(r, expected, data, "update")
}

// Move records an explicit position change, including the old and new sort.
func (ed *Editor) Move(r core.Record, expected *int64, data core.Data) (core.Record, error) {
	return ed.replace(r, expected, data, "move")
}

func (ed *Editor) replace(r core.Record, expected *int64, data core.Data, action string) (core.Record, error) {
	current, err := ed.Check(r.Kind, r.ID, expected)
	if err != nil {
		return core.Record{}, err
	}
	next := current
	next.Data = data
	return ed.record(&current, next, action)
}

// Delete creates a tombstone. A trash entry identifies this deletion only.
func (ed *Editor) Delete(r core.Record, expected *int64) error {
	current, err := ed.Check(r.Kind, r.ID, expected)
	if err != nil {
		return err
	}
	if isFileTarget(current.Kind) {
		current, err = ed.deleteFiles(current)
		if err != nil {
			return err
		}
	}
	next := current
	next.DeletedAt = &ed.Now
	_, err = ed.record(&current, next, "delete")
	return err
}

func (ed *Editor) record(before *core.Record, next core.Record, action string) (core.Record, error) {
	if len(ed.group.Ops) >= maxOperations {
		return core.Record{}, core.Rule("change_set_not_appendable")
	}
	next.Version++
	next.UpdatedAt = ed.Now
	next.By = ed.Actor.MemberID
	next = core.Clone(next)
	op := state.Operation{ID: core.NewID(), GroupID: ed.group.ID, Seq: len(ed.group.Ops) + 1, Action: action, Before: before, After: next, Fields: diff(before, next)}
	ed.group.Ops = append(ed.group.Ops, op)
	ed.delta.Ops = append(ed.delta.Ops, op)
	ed.image.Records[next.Key] = next
	if next.Kind == "journal" && before == nil {
		// Later commands in one batch may already edit this new entry.
		ed.ownJournals()[next.ID] = true
	}
	ed.delta.Records = append(ed.delta.Records, next)
	if next.DeletedAt != nil && journal.TrashKind(next.Kind) {
		t := state.Trash{ID: core.NewID(), Key: next.Key, BookID: ed.BookID, Version: next.Version, MemberID: next.By, DeletedAt: ed.Now, ExpiresAt: ed.Now.Add(30 * 24 * time.Hour)}
		ed.image.Trash[t.ID] = t
		ed.delta.AddTrash = append(ed.delta.AddTrash, t)
	}
	return core.Clone(next), nil
}

func diff(before *core.Record, after core.Record) []core.Data {
	var prev, curr core.Data
	if before != nil && before.DeletedAt == nil {
		prev = before.Data
	}
	if after.DeletedAt == nil {
		curr = after.Data
	}
	fields := []core.Data{}
	if after.Kind == "member" && prev != nil && curr != nil {
		was, now := prev["_user_id"] != nil, curr["_user_id"] != nil
		if was != now {
			fields = append(fields, core.Data{"name": "claimed", "before": was, "after": now})
		}
	}
	keys := slices.AppendSeq(slices.Collect(maps.Keys(prev)), maps.Keys(curr))
	slices.Sort(keys)
	for _, k := range slices.Compact(keys) {
		if strings.HasPrefix(k, "_") || reflect.DeepEqual(prev[k], curr[k]) {
			continue
		}
		fields = append(fields, core.Data{"name": k, "before": prev[k], "after": curr[k]})
	}
	return fields
}
