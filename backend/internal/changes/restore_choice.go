package changes

import (
	"maps"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// RestoreBookedChoice resolves a cycle only when the same two live records
// are linked on both sides of a snapshot. Detach, restore the choice, then
// restore the booking. Undo can traverse those same steps in reverse.
func (ed *Editor) RestoreBookedChoice(source, itemID, bookingID string, withoutPhoto bool) (bool, error) {
	snap, err := ed.Snapshot(source)
	if err != nil {
		return false, err
	}
	b, live := ed.Get("booking", bookingID)
	old, had := snap.View.Get("booking", bookingID)
	if !live || !had || b.Data.String("item_id") != itemID || old.Data.String("item_id") != itemID ||
		b.Data.String("_candidate_id") == old.Data.String("_candidate_id") {
		return false, nil
	}
	cur, live := ed.Get("item", itemID)
	_, had = snap.View.Get("item", itemID)
	if !live || !had || b.PrivateTo != "" || cur.PrivateTo != "" || ed.engine.guards["item"] == nil || ed.engine.guards["booking"] == nil {
		return false, &core.Error{Code: core.NotFound}
	}

	// A skipped booking (e.g. a former assignee) must never leave a
	// detached reservation. Validate all three live updates on a copy.
	v, img := *ed.View, *ed.image
	img.Records = maps.Clone(img.Records)
	v.image, v.retracted = &img, maps.Clone(v.retracted)
	trial := Editor{View: &v, previous: ed.previous, group: &state.Group{ID: ed.group.ID}, delta: &state.Delta{}}
	b.Data["item_id"] = nil
	delete(b.Data, "_candidate_id")
	if _, err = trial.Update(b, &b.Version, b.Data); err != nil {
		return false, err
	}
	if withoutPhoto {
		_, err = trial.RestoreWithoutPhoto(source, cur.Key)
	} else {
		_, err = trial.RestoreRecord(source, cur.Key, "")
	}
	if err != nil {
		return false, err
	}
	if _, err = trial.RestoreRecord(source, b.Key, ""); err != nil {
		return false, err
	}

	// Versions are sequential within this transaction. The only remaining
	// bound is group capacity, which aborts the entire restore on overflow.
	for _, op := range trial.delta.Ops {
		if _, err = ed.replace(*op.Before, &op.Before.Version, op.After.Data, op.Action); err != nil {
			return false, err
		}
	}
	return true, nil
}
