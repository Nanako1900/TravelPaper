package changes

import (
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// A named save is immutable. Reverting it changes only its visibility,
// using an append-only inverse operation. A final is an independent copy:
// hiding its source does not invalidate the agreed version.
func (ed *Editor) toggleMarker(before core.Record, originalID, inverseID string) (bool, error) {
	s := ed.image.Snapshots[before.ID]
	if s == nil || s.BookID != ed.BookID || s.Kind != "manual" && s.Kind != "final" || s.Kind != before.Data.String("kind") ||
		s.Hidden != (before.DeletedAt != nil) || ed.image.Reversed[originalID] != "" {
		return false, nil
	}
	if s.Kind == "final" && (ed.Actor.Via != core.Web || ed.group.Via != core.Web) {
		return false, &core.Error{Code: core.HumanOnly}
	}
	if len(ed.group.Ops) >= maxOperations {
		return false, core.Rule("change_set_not_appendable")
	}
	updated := *s
	updated.Hidden = !s.Hidden
	ed.image.Snapshots[s.ID] = &updated
	next := before
	next.Version++
	next.By = ed.Actor.MemberID
	next.UpdatedAt = ed.Now
	action := "create"
	next.DeletedAt = nil
	if updated.Hidden {
		action = "delete"
		next.DeletedAt = &ed.Now
	}
	op := state.Operation{ID: inverseID, GroupID: ed.group.ID, Seq: len(ed.group.Ops) + 1, Action: action, Before: &before, After: next, Fields: diff(&before, next)}
	ed.group.Ops = append(ed.group.Ops, op)
	ed.delta.Ops = append(ed.delta.Ops, op)
	ed.delta.Reversed[originalID] = inverseID
	ed.image.Reversed[originalID] = inverseID
	return true, nil
}

func (ed *Editor) approveMarker(op state.Operation) (bool, error) {
	if op.Before == nil || op.After.Data.String("kind") != "manual" {
		return false, nil
	}
	original := ed.originalOf(op)
	if original == nil {
		return false, nil
	}
	ok, err := ed.toggleMarker(*op.Before, op.Reverses, op.ID)
	if ok {
		ed.markReversed(original)
	}
	return ok, err
}
