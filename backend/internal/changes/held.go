package changes

import (
	"io/fs"
	"maps"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

// NoteInsertAfter remembers explicit placement only while assembling an
// AI proposal. A later confirmation resolves the anchor against that day.
func (ed *Editor) NoteInsertAfter(id, after string) {
	if ed.Actor.Via != core.MCP {
		return
	}
	if ed.insertAfter == nil {
		ed.insertAfter = make(map[string]string)
	}
	ed.insertAfter[id] = after
}

func decide(ed *Editor, c Command) (Result, error) {
	if len(c.Input) > 0 {
		return Result{}, core.Invalid("body")
	}
	if _, err := ed.Change(c.Target); err != nil {
		return Result{}, err
	}
	g := ed.image.Groups[c.Target]
	if g.UserID != ed.Actor.UserID || g.MemberID != ed.Actor.MemberID {
		return Result{}, &core.Error{Code: core.Forbidden}
	}
	if g.Status != "held" {
		return Result{}, core.Rule("not_held")
	}
	g.UpdatedAt, g.Closed = ed.Now, true
	ed.group = g
	if ed.Book().ID == "" {
		return ed.decideOpening(c.Name == "confirmChangeSet")
	}
	var skipped []core.Data
	if c.Name == "confirmChangeSet" {
		j := ed.journal()
		// Recheck the book at approval. A settlement may have completed
		// without advancing the version of the row selected for restoration.
		var settled bool
		if slices.ContainsFunc(g.Pending, func(op state.Operation) bool {
			return op.Restoring && affectsLedger(op)
		}) {
			var err error
			settled, err = ed.Settled()
			if err != nil {
				return Result{}, err
			}
		}
		// A concurrent writer can reach the same version number that a
		// skipped proposal would have produced. Do not adopt that writer's
		// version as the basis for subsequent edits of this record.
		blocked := make(map[core.Key]bool)
		accepted := make(map[string]bool)
		var order orderReplay
		for pending := g.Pending; len(pending) > 0; {
			op := pending[0]
			if op.CommandID != "" {
				n := 1
				for n < len(pending) && pending[n].CommandID == op.CommandID {
					n++
				}
				applied, err := ed.applyLinkedCommand(pending[:n], blocked)
				if err != nil {
					return Result{}, err
				}
				for _, part := range pending[:n] {
					accepted[part.ID] = applied
					if !applied {
						blocked[part.After.Key] = true
						skipped = append(skipped, outcome(part.ID, false))
					}
				}
				pending = pending[n:]
				continue
			}
			check := order.view(ed, pending, 0, nil, blocked)
			pending = pending[1:]
			if !j.Visible(op) {
				return Result{}, &core.Error{Code: core.NotFound}
			}
			key := op.After.Key
			if settled && op.Restoring && affectsLedger(op) {
				blocked[key] = true
				item := outcome(op.ID, false)
				item["reason"] = "settled"
				skipped = append(skipped, item)
				continue
			}
			if len(op.Fields) == 1 {
				if source := op.Fields[0].String("_source"); source != "" && !accepted[source] {
					blocked[key] = true
				}
			}
			if !blocked[key] {
				applied, err := ed.applyProposed(op, check, nil)
				if err != nil {
					return Result{}, err
				}
				blocked[key] = !applied
				accepted[op.ID] = applied
			}
			if blocked[key] {
				skipped = append(skipped, outcome(op.ID, false))
			}
		}
	}
	if len(g.Ops) == 0 {
		g.Status = "discarded"
		ed.delta.Groups = append(ed.delta.Groups, g)
	} else {
		g.Status = "applied"
		g.Pending = nil
		if err := ed.refreshLinks(); err != nil {
			return Result{}, err
		}
		// A summary may mention a skipped, private proposal. The resulting
		// public group must not retain that text after dropping its proposal.
		if len(skipped) != 0 {
			g.Summary = nil
		}
	}
	body, err := ed.Change(g.ID)
	if err != nil {
		return Result{}, err
	}
	if len(skipped) > 0 {
		body["skipped"] = skipped
	}
	return Result{Body: body, GroupID: g.ID}, nil
}

// Only ordinary edits have command boundaries. Run their replay guards
// in order on a private copy of the affected maps. Publish the complete
// command on success. Discard its record, trash and journal edits on a
// late conflict while retaining earlier independent commands.
func (ed *Editor) applyLinkedCommand(ops []state.Operation, blocked map[core.Key]bool) (bool, error) {
	if len(ops) < 2 || ops[0].ID != ops[0].CommandID {
		return false, fs.ErrInvalid
	}
	// Match ApplyChanges' per-command link projection. An earlier edit
	// of this same item must not absorb the new booking_id field.
	if err := ed.refreshLinks(); err != nil {
		return false, err
	}
	for _, op := range ops {
		if op.Reverses != "" || op.Restoring || op.After.Kind == "snapshot" {
			return false, fs.ErrInvalid
		}
		if !ed.journal().Visible(op) {
			return false, &core.Error{Code: core.NotFound}
		}
		if blocked[op.After.Key] {
			return false, nil
		}
	}
	trial, view, image := *ed, *ed.View, *ed.image
	group, delta := *ed.group, *ed.delta
	image.Records = maps.Clone(image.Records)
	image.Trash = maps.Clone(image.Trash)
	view.image = &image
	trial.View, trial.group, trial.delta = &view, &group, &delta
	var order orderReplay
	var removedLegs []core.Record
	for i, op := range ops {
		if applied, err := trial.applyProposed(op, order.view(&trial, ops, i, nil, blocked), removedLegs); err != nil || !applied {
			return false, err
		}
		if op.After.Kind == "leg" && op.Action == "delete" {
			removedLegs = append(removedLegs, op.After)
		}
	}
	if err := trial.refreshLinks(); err != nil {
		return false, err
	}
	ed.linkedThrough = trial.linkedThrough
	ed.image.Records, ed.image.Trash = image.Records, image.Trash
	ed.group.Ops, *ed.delta = group.Ops, delta
	return true, nil
}

// Pending snapshots describe intended content. No proposed timestamps,
// actors or version numbers become authoritative at confirmation time.
func (ed *Editor) applyProposed(op state.Operation, check *View, removedLegs []core.Record) (bool, error) {
	if op.Day != "" && !maps.Equal(op.DayVersions, ed.dayVersions(ed.image, op.Day)) {
		return false, nil
	}
	if op.After.Kind == "snapshot" {
		if op.Reverses != "" {
			return ed.approveMarker(op)
		}
		name := op.After.Data.String("name")
		if op.Before != nil || op.After.Data.String("kind") != "manual" || !fields.Text(name, 80) {
			return false, nil
		}
		ed.noteSnapshot(ed.saveImage(op.After.ID, "manual", &name, ed.image.Records), op.ID)
		return true, nil
	}
	var original *state.Group
	if op.Reverses != "" {
		original = ed.originalOf(op)
		if original == nil || ed.image.Reversed[op.Reverses] != "" {
			return false, nil
		}
	}
	current, exists := ed.image.Records[op.After.Key]
	fromSnapshot := op.Restoring && op.Reverses == ""
	purged := false
	if !exists && fromSnapshot && op.Before != nil && op.Before.DeletedAt != nil {
		current, exists = ed.previousDeletion(op.After.Key)
		purged = exists
	}
	next := op.After
	var before *core.Record
	if op.Before == nil {
		if exists {
			return false, nil
		}
		next.Version = 0
		next.CreatedAt = ed.Now
		if next.Kind == "item" && !fromSnapshot && original == nil && ed.engine.itemPosition != nil {
			// Separate held calls may have planned the same gap. Only a
			// fresh creation should be placed again. The ordinary guard
			// still rejects any newly displaced leg.
			key := ed.engine.itemPosition(ed.View, next, removedLegs, op.InsertAfter)
			if key == "" {
				return false, nil
			}
			next.Data = maps.Clone(next.Data)
			next.Data["sort"] = key
		}
	} else {
		if !exists || op.Before.Key != current.Key || op.Before.Version != current.Version || !ed.visible(current) || (current.DeletedAt != nil) != (op.Before.DeletedAt != nil) {
			return false, nil
		}
		before = &current
		next.Version = current.Version
		next.CreatedAt = current.CreatedAt
		if next.Kind == "item" && op.Action == "update" && current.Data.String("sort") != next.Data.String("sort") &&
			op.Before.Data.String("sort") == next.Data.String("sort") {
			// A later booking projection must not restore the provisional key.
			next.Data = maps.Clone(next.Data)
			next.Data["sort"] = current.Data["sort"]
		}
	}
	next.DeletedAt = nil
	if op.Action == "delete" {
		next.DeletedAt = &ed.Now
	}
	// An approval can mix inverse operations, snapshot restores and
	// regular edits. Never let a prior reversal relax a regular guard.
	retracted := ed.retracted
	if op.Restoring || original != nil {
		if retracted == nil {
			retracted = make(map[core.Key]bool)
		}
		ed.retracted = retracted
	} else {
		ed.retracted = nil
	}
	ed.fromSnapshot = fromSnapshot
	_, err := ed.historicalAt(check, before, next, op.Action)
	ed.fromSnapshot = false
	ed.retracted = retracted
	if err != nil {
		if skipConflict(err) {
			return false, nil
		}
		return false, err
	}
	if purged {
		ed.recreate(current)
	}
	// Preserve the identity users saw while the proposal was held.
	ed.copyReorder(op)
	ed.group.Ops[len(ed.group.Ops)-1].ID = op.ID
	ed.delta.Ops[len(ed.delta.Ops)-1].ID = op.ID
	if op.Restoring || original != nil {
		ed.retracted[next.Key] = next.DeletedAt != nil
	}
	if original != nil {
		ed.image.Reversed[op.Reverses] = op.ID
		ed.delta.Reversed[op.Reverses] = op.ID
		ed.markReversed(original)
	}
	return true, nil
}

func (ed *Editor) originalOf(inverse state.Operation) *state.Group {
	for _, g := range ed.image.Groups {
		for _, op := range g.Ops {
			if op.ID == inverse.Reverses && op.After.Key == inverse.After.Key && ed.journal().Visible(op) {
				return g
			}
		}
	}
	return nil
}
