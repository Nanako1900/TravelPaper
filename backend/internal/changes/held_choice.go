package changes

import (
	"maps"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// A choice projects the selected option onto the item. The placeholder
// remains distinct so cancelling can restore edits made before selection.
var heldChoiceFields = []string{"place", "estimate", "estimate_per_person", "links", "note", "stay", "transport"}

func heldSlot(item core.Data) core.Data {
	slot := item.Pick(heldChoiceFields...)
	slot["name"], slot["cover_photo_id"] = item["title"], item["cover_photo_id"]
	return slot
}

func projectHeldChoice(item, option core.Data) {
	item["title"] = option["name"]
	for _, key := range heldChoiceFields {
		item[key] = option[key]
	}
}

func mergeHeldChoice(out, before, after, current, mask core.Data) {
	old, selected := before.String("chosen_candidate_id"), out.String("chosen_candidate_id")
	choosing := old != after.String("chosen_candidate_id") || mask["chosen_candidate_id"] != nil
	slot := core.Object(current["_slot"])
	if selected == "" {
		if choosing && slot != nil {
			projectHeldChoice(out, slot)
		} else if old != "" {
			// This edit addressed a formerly selected candidate. The
			// placeholder has since been restored by this same approval.
			projectHeldChoice(out, heldSlot(current))
			out["cover_photo_id"] = current["cover_photo_id"]
		}
		return
	}
	index := out.CandidateIndex(selected)
	if index < 0 {
		return // the ordinary guard rejects a missing selection
	}
	switch {
	case choosing:
		if slot == nil {
			slot = heldSlot(current)
		}
		out["_slot"] = slot
		if current.String("chosen_candidate_id") != selected {
			out["cover_photo_id"] = nil
		}
	case old == "" && slot != nil:
		// An edit made against an undecided item targets its original
		// placeholder even if a preceding proposal just chose an option.
		keys := maps.Clone(mask)
		if mask["title"] != nil {
			keys["name"] = true
		}
		out["_slot"] = mergeProposal(heldSlot(before), heldSlot(after), slot, keys)
		out["cover_photo_id"] = current["cover_photo_id"]
	}
	rows, _ := out["candidates"].([]any)
	projectHeldChoice(out, core.Object(rows[index]))
}
