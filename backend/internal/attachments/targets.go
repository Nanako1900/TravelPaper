package attachments

import (
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func destination(v *changes.View, target, photo core.Data, exclude string) (string, string, error) {
	if target == nil && photo == nil {
		return "inbox", v.Actor.UserID, nil
	}
	kind, id := target.String("type"), target.String("id")
	if !fields.Only(target, "type", "id") || len(target) != 2 {
		return "", "", core.Invalid("target")
	}
	if photo != nil {
		if err := checkPhotoTarget(v, kind, id, photo.String("origin"), exclude == ""); err != nil {
			return "", "", err
		}
		if reached(v, target, exclude, true) {
			return "", "", core.Rule("photo_limit")
		}
		return "photo", "", nil
	}
	if !core.ValidID(id) || !slices.Contains([]string{"expense", "item", "booking"}, kind) {
		return "", "", core.Invalid("target")
	}
	row, ok := v.Get(kind, id)
	if !ok {
		return "", "", missing()
	}
	if reached(v, target, exclude, false) {
		return "", "", core.Rule("attachment_limit")
	}
	if kind == "expense" {
		return "receipt", row.PrivateTo, nil
	}
	return "voucher", "", nil
}

func reached(v *changes.View, target core.Data, exclude string, photo bool) bool {
	limit := maxVouchers
	if photo {
		limit = maxPhotos
	}
	for _, r := range v.Attached(core.Key{Kind: target.String("type"), ID: target.String("id")}) {
		if r.ID != exclude && (r.Data.String("role") == "photo") == photo {
			limit--
			if limit == 0 {
				return true
			}
		}
	}
	return false
}

func photoTarget(v *changes.View, kind, id, origin string) error {
	return checkPhotoTarget(v, kind, id, origin, false)
}

func checkPhotoTarget(v *changes.View, kind, id, origin string, uploading bool) error {
	if kind == "day" {
		if !fields.Date(id) {
			return core.Invalid("target")
		}
		book := v.Book().Data
		if id < book.String("start_date") || id > book.String("end_date") {
			return missing()
		}
		return nil
	}
	if !core.ValidID(id) || kind != "book" && kind != "item" && kind != "candidate" {
		return core.Invalid("target")
	}
	row, ok := v.Get(kind, id)
	if kind == "candidate" {
		row, ok = v.CandidateParent(id)
	}
	if !ok || row.PrivateTo != "" {
		return missing()
	}
	// Existing slot photos can still be read and restored on cancellation.
	// New photos belong to a specific candidate, even after a choice is made.
	if uploading && kind == "item" && row.Data["candidates"] != nil {
		return core.Invalid("target")
	}
	if row.Kind == "item" && restricted(row.Data.String("type"), origin) {
		return core.Rule("photo_origin_restricted")
	}
	return nil
}

func restricted(kind, origin string) bool {
	return origin == "ai_generated" && (kind == "stay" || kind == "sight")
}

func matches(r core.Record, kind, id string) bool {
	target := core.Object(r.Data["target"])
	return target.String("type") == kind && target.String("id") == id
}

// CheckPrimary keeps an explicitly selected cover on its own target. A
// change of item type must also recheck all current photos, not just its cover.
func CheckPrimary(v *changes.View, kind, id, selected, itemType string) error {
	if selected != "" {
		r, ok := v.Get("attachment", selected)
		if !ok || !matches(r, kind, id) || r.PrivateTo != "" || r.Data.String("role") != "photo" || r.Data.String("visibility") != "book" {
			return missing()
		}
	}
	if (kind == "item" || kind == "candidate") && restricted(itemType, "ai_generated") {
		for _, r := range v.Attached(core.Key{Kind: kind, ID: id}) {
			if core.Object(r.Data["photo"]).String("origin") == "ai_generated" {
				return core.Rule("photo_origin_restricted")
			}
		}
	}
	return nil
}
