package itinerary

import (
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

func editCandidate(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	item, err := ed.Check("item", c.Target, c.Version)
	if err != nil {
		return changes.Result{}, err
	}
	if item.Data["candidates"] == nil {
		return changes.Result{}, &core.Error{Code: core.NotFound}
	}
	if err = changeCandidate(ed, item, c); err != nil {
		return changes.Result{}, err
	}
	if err = checkCandidates(ed.View, item.Data); err != nil {
		return changes.Result{}, err
	}
	if err = checkPhotos(ed.View, item.ID, item.Data); err != nil {
		return changes.Result{}, err
	}
	if c.Name == "removeCandidate" {
		// Delete files only after validating the resulting list. Reversal
		// traverses the operations backwards and restores their target first.
		for _, r := range ed.Attached(core.Key{Kind: "candidate", ID: c.CandidateID}) {
			if err = ed.Delete(r, &r.Version); err != nil {
				return changes.Result{}, err
			}
		}
	}
	next, err := ed.Update(item, c.Version, item.Data)
	if err != nil {
		return changes.Result{}, err
	}
	return saved(ed, next, nil, 200)
}

func changeCandidate(ed *changes.Editor, item core.Record, c changes.Command) error {
	d, rows := item.Data, candidateList(item.Data)
	switch c.Name {
	case "addCandidate":
		option, err := mergeOption(nil, c.Input)
		if err != nil {
			return err
		}
		option["id"] = reservedOptionID(c.NewCandidateIDs, 0)
		d["candidates"] = append(rows, option)
		return nil
	case "orderCandidates":
		return orderCandidates(d, c.Input)
	case "chooseCandidate", "cancelChoice":
		return decide(ed, item, c)
	}
	idx := candidateAt(d, c.CandidateID)
	if idx < 0 {
		return &core.Error{Code: core.NotFound}
	}
	selected := d.String("chosen_candidate_id") == c.CandidateID
	if c.Name == "removeCandidate" {
		if len(c.Input) != 0 {
			return core.Invalid("body")
		}
		if selected {
			return core.Rule("candidate_selected")
		}
		d["candidates"] = slices.Delete(rows, idx, idx+1)
		return nil
	}
	option, err := mergeOption(core.Object(rows[idx]), c.Input)
	if err != nil {
		return err
	}
	rows[idx] = option
	if selected {
		applyOption(d, option)
	}
	return nil
}

func orderCandidates(d, input core.Data) error {
	ids := array[string](input["candidate_ids"], 6)
	if !fields.Only(input, "candidate_ids") || len(ids) != len(candidateList(d)) {
		return core.Invalid("candidate_ids")
	}
	seen := make(map[string]bool, len(ids))
	rows := make([]any, len(ids))
	for i, raw := range ids {
		id, _ := raw.(string)
		if !core.ValidID(id) || seen[id] {
			return core.Invalid("candidate_ids")
		}
		at := candidateAt(d, id)
		if at < 0 {
			return &core.Error{Code: core.NotFound}
		}
		seen[id] = true
		rows[i] = candidateList(d)[at]
	}
	d["candidates"] = rows
	return nil
}

func decide(ed *changes.Editor, item core.Record, c changes.Command) error {
	d := item.Data
	previous := d.String("chosen_candidate_id")
	if c.Name == "cancelChoice" {
		if len(c.Input) != 0 {
			return core.Invalid("body")
		}
		if previous == "" {
			return core.Rule("item_undecided")
		}
		slot := core.Object(d["_slot"])
		applyOption(d, slot)
		d["cover_photo_id"] = nil
		if id := slot.String("cover_photo_id"); id != "" && schedule.Photo(ed.View, id) {
			d["cover_photo_id"] = id
		}
		d["chosen_candidate_id"] = nil
		delete(d, "_slot")
	} else {
		id := c.Input.String("candidate_id")
		if !fields.Only(c.Input, "candidate_id") || !core.ValidID(id) {
			return core.Invalid("candidate_id")
		}
		idx := candidateAt(d, id)
		if idx < 0 {
			return &core.Error{Code: core.NotFound}
		}
		if previous == id {
			return nil
		}
		if previous == "" {
			slot := itemOption(d)
			slot["cover_photo_id"] = d["cover_photo_id"]
			d["_slot"] = slot
		}
		applyOption(d, core.Object(candidateList(d)[idx]))
		d["chosen_candidate_id"], d["cover_photo_id"] = id, nil
	}
	// Never carry a reservation over to a different property or service.
	// Undo restores the decided item before reattaching the booking.
	delete(d, "booking_requested")
	return schedule.SyncBooking(ed, item, false)
}

// Do not let an old edit orphan a later photo, even when the photo did
// not advance the item revision. Creation and deletion use opposite order.
func protectOptions(v *changes.View, current *core.Record, next core.Record) error {
	if current != nil && current.DeletedAt == nil {
		for _, raw := range candidateList(current.Data) {
			id := core.Object(raw).String("id")
			if (next.DeletedAt != nil || candidateAt(next.Data, id) < 0) && len(v.Attached(core.Key{Kind: "candidate", ID: id})) > 0 {
				return &core.Error{Code: core.NotFound}
			}
		}
	}
	if next.DeletedAt != nil {
		return nil
	}
	if booking, linked := schedule.Linked(v, next.ID); linked {
		if core.Undecided(next.Data) {
			return core.Rule("item_undecided")
		}
		if !schedule.BookingMatches(booking.Data, next.Data) {
			return &core.Error{Code: core.NotFound}
		}
	}
	return checkCandidates(v, next.Data)
}
