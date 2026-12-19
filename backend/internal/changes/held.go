package changes

import (
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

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
		// A concurrent writer can reach the same version number that a
		// skipped proposal would have produced. Do not adopt that writer's
		// version as the basis for subsequent edits of this record.
		blocked := make(map[core.Key]bool)
		accepted := make(map[string]bool)
		for _, op := range g.Pending {
			if !j.Visible(op) {
				return Result{}, &core.Error{Code: core.NotFound}
			}
			key := op.After.Key
			if len(op.Fields) == 1 {
				if source := op.Fields[0].String("_source"); source != "" && !accepted[source] {
					blocked[key] = true
				}
			}
			if !blocked[key] {
				applied, err := ed.applyProposed(op)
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

// Pending snapshots describe intended content. No proposed timestamps,
// actors or version numbers become authoritative at confirmation time.
func (ed *Editor) applyProposed(op state.Operation) (bool, error) {
	if op.After.Kind == "snapshot" {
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
		if ed.retracted == nil {
			ed.retracted = make(map[core.Key]bool)
		}
	}
	current, exists := ed.image.Records[op.After.Key]
	next := op.After
	var before *core.Record
	if op.Before == nil {
		if exists {
			return false, nil
		}
		next.Version = 0
		next.CreatedAt = ed.Now
	} else {
		if !exists || op.Before.Key != current.Key || op.Before.Version != current.Version || !ed.visible(current) || (current.DeletedAt != nil) != (op.Before.DeletedAt != nil) {
			return false, nil
		}
		before = &current
		next.Version = current.Version
		next.CreatedAt = current.CreatedAt
	}
	next.DeletedAt = nil
	if op.Action == "delete" {
		next.DeletedAt = &ed.Now
	}
	if _, err := ed.historical(before, next, op.Action); err != nil {
		if skipConflict(err) {
			return false, nil
		}
		return false, err
	}
	// Preserve the identity users saw while the proposal was held.
	ed.group.Ops[len(ed.group.Ops)-1].ID = op.ID
	ed.delta.Ops[len(ed.delta.Ops)-1].ID = op.ID
	if original != nil {
		ed.retracted[next.Key] = next.DeletedAt != nil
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
