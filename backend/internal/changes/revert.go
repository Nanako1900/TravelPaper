package changes

import (
	"maps"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func revert(ed *Editor, c Command) (Result, error) {
	if _, err := ed.Change(c.Target); err != nil {
		return Result{}, err
	}
	original := ed.image.Groups[c.Target]
	if original.Status != "applied" && original.Status != "partially_reverted" {
		return Result{}, core.Rule("not_applied")
	}
	ops, err := ed.selectOps(original, c.Input)
	if err != nil {
		return Result{}, err
	}
	// The result is returned in original order, while dependent operations
	// execute in reverse. Logical versions never get persisted.
	versions := make(map[core.Key]int64)
	ed.retracted = make(map[core.Key]bool)
	results := make([]core.Data, len(ops))
	for i, op := range slices.Backward(ops) {
		if !ed.hasLinkSource(op, ops) {
			results[i] = outcome(op.ID, false)
			continue
		}
		ok, invertErr := ed.invert(op, versions)
		if invertErr != nil {
			return Result{}, invertErr
		}
		results[i] = outcome(op.ID, ok)
	}
	body := core.Data{"results": results, "change_set": nil}
	if len(ed.delta.Ops) > 0 {
		if err = ed.refreshLinks(); err != nil {
			return Result{}, err
		}
		original.UpdatedAt = ed.Now
		original.Status = "reverted"
		for _, op := range original.Ops {
			if ed.image.Reversed[op.ID] == "" {
				original.Status = "partially_reverted"
				break
			}
		}
		ed.delta.Groups = append(ed.delta.Groups, original)
		ed.image.Groups[ed.group.ID] = ed.group
		body["change_set"], err = ed.Change(ed.group.ID)
		if err != nil {
			return Result{}, err
		}
	}
	return Result{Body: body}, nil
}

func outcome(id string, reverted bool) core.Data {
	if reverted {
		return core.Data{"op_id": id, "outcome": "reverted", "reason": nil}
	}
	return core.Data{"op_id": id, "outcome": "skipped", "reason": "changed_since"}
}

func (ed *Editor) selectOps(g *state.Group, input core.Data) ([]state.Operation, error) {
	if _, ok := input["op_ids"]; len(input) > 0 && (!ok || len(input) > 1) {
		return nil, core.Invalid("body")
	}
	selected := map[string]bool{}
	if raw, present := input["op_ids"]; present {
		ids, ok := core.Clone[any](raw).([]any)
		if !ok || len(ids) == 0 || len(ids) > maxOperations {
			return nil, core.Invalid("op_ids")
		}
		for _, val := range ids {
			id, _ := val.(string)
			if !core.ValidID(id) || selected[id] {
				return nil, core.Invalid("op_ids")
			}
			selected[id] = true
		}
	}
	j := ed.journal()
	var ops []state.Operation
	for _, op := range g.Ops {
		if !j.Visible(op) || ed.image.Reversed[op.ID] != "" || len(input) != 0 && !selected[op.ID] {
			continue
		}
		ops = append(ops, op)
		delete(selected, op.ID)
	}
	if len(selected) != 0 {
		return nil, core.Invalid("op_ids")
	}
	if len(ops) == 0 {
		return nil, core.Rule("not_applied")
	}
	return ops, nil
}

func (ed *Editor) invert(op state.Operation, versions map[core.Key]int64) (bool, error) {
	key := op.After.Key
	current, exists := ed.image.Records[key]
	if !exists || !ed.visible(current) {
		return false, nil
	}
	v, ok := versions[key]
	if !ok {
		v = current.Version
	}
	if v != op.After.Version {
		return false, nil
	}
	next := current
	action := "update"
	switch {
	case op.Before == nil && key.Kind == "day":
		next.Data = core.Data{"title": nil, "photo_id": nil, "city": nil}
	case op.Before == nil || op.Before.DeletedAt != nil:
		next.DeletedAt = &ed.Now
		action = "delete"
	default:
		next.Data = maps.Clone(op.Before.Data)
		next.PrivateTo = op.Before.PrivateTo
		next.DeletedAt = nil
		if current.DeletedAt != nil {
			action = "create"
		} else if op.Action == "move" {
			action = "move"
		}
	}
	if _, err := ed.historical(&current, next, action); err != nil {
		if skipConflict(err) {
			return false, nil
		}
		return false, err
	}
	if op.Before != nil {
		versions[key] = op.Before.Version
	} else {
		versions[key] = 0
	}
	last := ed.delta.Ops[len(ed.delta.Ops)-1]
	ed.retracted[key] = last.After.DeletedAt != nil
	ed.delta.Reversed[op.ID] = last.ID
	ed.image.Reversed[op.ID] = last.ID
	return true, nil
}
