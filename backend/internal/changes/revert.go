package changes

import (
	"maps"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func revert(ed *Editor, c Command) (Result, error) {
	original := ed.image.Groups[c.Target]
	// Check the same status as the caller's activity page. Validating
	// op_ids against a hidden remainder would disclose private expenses.
	switch ed.journal().StatusOf(original) {
	case "":
		return Result{}, &core.Error{Code: core.NotFound}
	case "applied", "partially_reverted":
	default:
		return Result{}, core.Rule("not_applied")
	}
	if c.Name == "undoChange" &&
		(ed.Actor.Via != core.MCP || original.Via != core.MCP || original.ConnectionID != ed.Actor.AIConnectionID ||
			original.MemberID != ed.Actor.MemberID || original.UserID != ed.Actor.UserID) {
		return Result{}, &core.Error{Code: core.Forbidden}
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
	// Projected updates are reversible only when their owning write
	// actually succeeded. Run the source first regardless of journal order.
	deferred := make(map[string][]int)
	applied := make(map[string]bool)
	var order orderReplay
	apply := func(i int) error {
		op := ops[i]
		ok, invertErr := ed.invert(op, versions, order.view(ed, ops, i, versions, nil))
		if invertErr != nil {
			return invertErr
		}
		if ok && order.id != "" {
			order.markInverse(ed.delta.Ops[len(ed.delta.Ops)-1])
		}
		results[i] = outcome(op.ID, ok)
		applied[op.ID] = ok
		return nil
	}
	for i, op := range slices.Backward(ops) {
		if len(op.Fields) == 1 {
			source := op.Fields[0].String("_source")
			if source != "" && !applied[source] {
				results[i] = outcome(op.ID, false)
				deferred[source] = append(deferred[source], i)
				continue
			}
		}
		if err = apply(i); err != nil {
			return Result{}, err
		}
		if applied[op.ID] {
			for _, index := range deferred[op.ID] {
				if err = apply(index); err != nil {
					return Result{}, err
				}
			}
		}
	}
	body := core.Data{"results": results, "change_set": nil}
	if len(ed.delta.Ops) > 0 {
		if err = ed.refreshLinks(); err != nil {
			return Result{}, err
		}
		ed.markReversed(original)
		ed.image.Groups[ed.group.ID] = ed.group
		body["change_set"], err = ed.Change(ed.group.ID)
		if err != nil {
			return Result{}, err
		}
	}
	return Result{Body: body}, nil
}

func (ed *Editor) markReversed(original *state.Group) {
	original.UpdatedAt = ed.Now
	original.Status = "reverted"
	for _, op := range original.Ops {
		if ed.image.Reversed[op.ID] == "" {
			original.Status = "partially_reverted"
			break
		}
	}
	if !slices.Contains(ed.delta.Groups, original) {
		ed.delta.Groups = append(ed.delta.Groups, original)
	}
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

func (ed *Editor) invert(op state.Operation, versions map[core.Key]int64, check *View) (bool, error) {
	key := op.After.Key
	if key.Kind == "snapshot" {
		return ed.toggleMarker(op.After, op.ID, core.NewID())
	}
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
		// An earlier inverse may just have restored this row. Recover
		// business fields without reviving a previous deletion's ID.
		if restored := current.Data.String("_restored_from"); restored != "" {
			next.Data["_restored_from"] = restored
		} else {
			delete(next.Data, "_restored_from")
		}
		next.PrivateTo = op.Before.PrivateTo
		next.DeletedAt = nil
		if current.DeletedAt != nil {
			action = "create"
		} else if op.Action == "move" {
			action = "move"
		}
	}
	if _, err := ed.historicalAt(check, &current, next, action); err != nil {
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
	last := &ed.delta.Ops[len(ed.delta.Ops)-1]
	if len(op.Fields) == 1 && op.Fields[0].String("_source") != "" {
		// The net change can be zero after two moves in one group. Preserve
		// each intermediate projection and its inverse for a later redo.
		f := op.Fields[0]
		last.Fields = []core.Data{{"name": f["name"], "before": f["after"], "after": f["before"], "_source": ed.delta.Reversed[f.String("_source")]}}
		ed.group.Ops[last.Seq-1].Fields = last.Fields
	}
	ed.retracted[key] = last.After.DeletedAt != nil
	ed.delta.Reversed[op.ID] = last.ID
	ed.image.Reversed[op.ID] = last.ID
	return true, nil
}
