package attachments

import (
	"cmp"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func project(v *changes.View, r core.Record) core.Data {
	d := r.Public()
	if p := core.Object(d["photo"]); p != nil {
		d["photo"] = core.Data{"origin": p["origin"], "source_name": p["source_name"], "source_url": p["source_url"]}
	}
	base := "/api/v1/books/" + v.BookID + "/attachments/" + r.ID
	d["urls"] = core.Data{"content": base + "/content", "thumb": base + "/thumb"}
	return d
}

// Read checks both the current attachment and the destination in the
// same authorized view. Neither callers nor storage select a book by key.
func Read(v *changes.View, id string) (core.Record, error) {
	r, ok := v.Get("attachment", id)
	if !ok || r.Data.String("visibility") != visibility(r.PrivateTo) {
		return core.Record{}, missing()
	}
	target := core.Object(r.Data["target"])
	switch r.Data.String("role") {
	case "inbox":
		if r.PrivateTo != v.Actor.UserID || target != nil {
			return core.Record{}, missing()
		}
	case "photo":
		if r.PrivateTo != "" || photoTarget(v, target.String("type"), target.String("id"), core.Object(r.Data["photo"]).String("origin")) != nil {
			return core.Record{}, missing()
		}
	case "voucher", "receipt":
		kind := target.String("type")
		if r.Data.String("role") == "receipt" && kind != "expense" ||
			r.Data.String("role") == "voucher" && (kind != "item" && kind != "booking" || r.PrivateTo != "") {
			return core.Record{}, missing()
		}
		dst, exists := v.Get(target.String("type"), target.String("id"))
		if !exists || dst.PrivateTo != r.PrivateTo {
			return core.Record{}, missing()
		}
	default:
		return core.Record{}, missing()
	}
	return projectCredit(r), nil
}

// Inbox returns this account's most recent uploads first.
func Inbox(v *changes.View) []core.Data {
	items := v.List("attachment")
	items = slices.DeleteFunc(items, func(r core.Record) bool { return r.Data.String("role") != "inbox" || r.PrivateTo != v.Actor.UserID })
	slices.SortFunc(items, func(a, b core.Record) int { return chronological(b, a) })
	result := make([]core.Data, len(items))
	for i, r := range items {
		result[i] = v.Render(r)
	}
	return result
}

func chronological(a, b core.Record) int {
	if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
		return c
	}
	return cmp.Compare(a.ID, b.ID)
}

// Include adds the visible reverse links. An empty explicit selection
// falls back to the oldest remaining photo for this target.
func Include(v *changes.View, kind, id string, d core.Data) {
	rows := v.Attached(core.Key{Kind: kind, ID: id})
	slices.SortFunc(rows, chronological)
	photos, files := []any{}, []any{}
	for _, r := range rows {
		if r.Data.String("role") == "photo" {
			photos = append(photos, r.ID)
		} else {
			files = append(files, r.ID)
		}
	}
	if len(photos) != 0 {
		d["photo_ids"] = photos
		field := "cover_photo_id"
		if kind == "day" {
			field = "photo_id"
		}
		if d[field] == nil {
			d[field] = photos[0]
		}
	}
	if kind == "expense" || kind == "item" || kind == "booking" && len(files) > 0 {
		d["attachment_ids"] = files
	}
}
