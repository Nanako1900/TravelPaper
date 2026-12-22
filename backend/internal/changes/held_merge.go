package changes

import (
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// An explicit clear can equal the committed value but undo an earlier
// held set. Keep the key tree of direct PATCHes, without duplicating
// their values or treating a handler's other writes as user input.
func notePatch(ops []state.Operation, cmd Command) {
	if !strings.HasPrefix(cmd.Name, "patch") {
		return
	}
	for i := range ops {
		op := &ops[i]
		if op.After.ID != cmd.Target || op.Action != "update" && op.After.Kind != "day" {
			continue
		}
		mask := patchKeys(cmd.Input)
		chosen := op.After.Data.String("chosen_candidate_id")
		switch {
		case cmd.Name == "patchCandidate":
			op.Explicit = core.Data{"candidates": core.Data{cmd.CandidateID: mask}}
			if chosen == cmd.CandidateID {
				maps.Copy(op.Explicit, mask)
				if mask["name"] != nil {
					op.Explicit["title"] = true
				}
			}
		case cmd.Name == "patchItem" && chosen != "":
			option := maps.Clone(mask)
			if mask["title"] != nil {
				option["name"] = true
			}
			mask["candidates"] = core.Data{chosen: option}
			op.Explicit = mask
		default:
			op.Explicit = mask
		}
	}
}

func patchKeys(input core.Data) core.Data {
	out := make(core.Data, len(input))
	for k, raw := range input {
		out[k] = true
		if sub := core.Object(raw); sub != nil {
			out[k] = patchKeys(sub)
		}
	}
	return out
}

// Each call starts from the committed book. Commands inside a batch can
// also see provisional versions produced by earlier commands in that batch.
// Only versions added under this approval's book lock can be reconciled.
func (ed *Editor) prepareProposal(op *state.Operation, current core.Record, exists bool, removed []core.Record) bool {
	next := &op.After
	base, committed := ed.previous.Records[next.Key]
	ordinary := !op.Restoring && op.Reverses == ""
	move := ordinary && next.Kind == "item" && op.Action == "move" && op.InsertAfter != nil
	if op.Before == nil && exists && !committed && ordinary && next.Kind == "day" && op.Action == "create" {
		// Version zero is a sparse, empty day. Two independent PATCHes
		// become one creation followed by an update of that same day.
		op.Before = &core.Record{Key: next.Key, Data: core.Data{"city": nil, "title": nil, "photo_id": nil}}
		op.Action = "update"
	}
	if op.Before == nil {
		if exists {
			return false
		}
		next.Version, next.CreatedAt = 0, ed.Now
	} else {
		before := op.Before
		if !exists || before.Key != current.Key || !ed.visible(current) ||
			(current.DeletedAt != nil) != (before.DeletedAt != nil) {
			return false
		}
		if ordinary && current.Version > base.Version {
			if before.Version < base.Version || before.Version > current.Version || before.PrivateTo != current.PrivateTo {
				return false
			}
			if !move {
				next.Data = mergeProposal(before.Data, next.Data, current.Data, op.Explicit)
			}
		} else if before.Version != current.Version {
			return false
		}
		op.Before = &current
		next.Version, next.CreatedAt = current.Version, current.CreatedAt
	}
	if move || ordinary && next.Kind == "item" && op.Before == nil && ed.engine.itemPosition != nil {
		return ed.placeProposal(op, removed)
	}
	return true
}

func (ed *Editor) placeProposal(op *state.Operation, removed []core.Record) bool {
	next := &op.After
	if next.Data == nil || ed.engine.itemPosition == nil {
		return false
	}
	if op.Action == "move" {
		if op.Before == nil || op.Before.Data == nil {
			return false
		}
		// Date is explicit, even when it matched the proposal's baseline.
		// Shift the stays on a detached copy of the live item.
		date := next.Data["date"]
		next.Data = core.Clone(op.Before.Data)
		next.Data["date"] = date
	} else {
		next.Data = maps.Clone(next.Data)
	}
	key := ed.engine.itemPosition(ed.View, *next, removed, op.InsertAfter)
	if key == "" {
		return false
	}
	next.Data["sort"] = key
	return true
}

// Pending records are complete documents. Replay only the differences,
// including internal fields omitted from the public journal. Like PATCH,
// nested objects merge, arrays replace and explicit nulls remain nulls.
func mergeProposal(before, after, current, mask core.Data) core.Data {
	out := make(core.Data, len(current))
	maps.Copy(out, current)
	for key := range before {
		if _, exists := after[key]; !exists {
			delete(out, key)
		}
	}
	for key, value := range after {
		old, exists := before[key]
		if exists && mask[key] == nil && reflect.DeepEqual(old, value) {
			continue
		}
		if key == "candidates" && old != nil && value != nil && !reflect.DeepEqual(old, current[key]) {
			value = mergeCandidateEdits(before, after, current, core.Object(mask[key]))
		} else if a, b, c := core.Object(old), core.Object(value), core.Object(current[key]); a != nil && b != nil && c != nil {
			value = mergeProposal(a, b, c, core.Object(mask[key]))
		}
		out[key] = value
	}
	return out
}

// Candidates have their own IDs and edit commands despite sharing the
// item's version. Never replace an entire list for a one-candidate edit.
func mergeCandidateEdits(before, after, current, mask core.Data) []any {
	old, _ := before["candidates"].([]any)
	next, _ := after["candidates"].([]any)
	live, _ := current["candidates"].([]any)
	out := slices.Clone(live)
	for _, raw := range next {
		row := core.Object(raw)
		id := row.String("id")
		i, j := before.CandidateIndex(id), current.CandidateIndex(id)
		switch {
		case i < 0:
			out = append(out, raw)
		case j >= 0:
			out[j] = mergeProposal(core.Object(old[i]), row, core.Object(live[j]), core.Object(mask[id]))
		case mask[id] != nil || !reflect.DeepEqual(old[i], raw):
			// Editing a removed candidate cannot be validated by the item guard.
			return nil
		}
	}
	return slices.DeleteFunc(out, func(raw any) bool {
		id := core.Object(raw).String("id")
		return before.CandidateIndex(id) >= 0 && after.CandidateIndex(id) < 0
	})
}
