package history

import (
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

// Check ownership on each side, including tombstones, and the live
// destination before computing differences, counts or version conflicts.
func readable(v *changes.View, key core.Key) bool {
	if !v.CanReadHistory(key) {
		return false
	}
	if key.Kind == "attachment" && v.CanRestoreFiles() {
		if _, live := v.Get(key.Kind, key.ID); live {
			_, err := attachments.Read(v, key.ID)
			return err == nil
		}
	}
	return true
}

// Project only validated references. In particular, never copy a nested
// target map from an old snapshot into a response.
func fileReference(v *changes.View, row core.Record) core.Data {
	role := row.Data.String("role")
	ref := core.Data{}
	switch role {
	case "inbox", "receipt", "voucher", "photo":
		ref["role"] = role
	default:
		return ref
	}
	target := core.Object(row.Data["target"])
	kind, id := target.String("type"), target.String("id")
	if len(target) != 2 || kind == "day" && !fields.Date(id) || kind != "day" && !core.ValidID(id) {
		return ref
	}
	if _, err := attachments.Read(v, row.ID); err == nil {
		ref["target"] = core.Data{"type": kind, "id": id}
	}
	return ref
}

func fileTarget(r core.Record) core.Key {
	t := core.Object(r.Data["target"])
	return core.Key{Kind: t.String("type"), ID: t.String("id")}
}

func (d difference) attachmentSection(before, after image) string {
	if d.after.Data["target"] == nil && d.before.ID != "" {
		return fileSection(d.before, before)
	}
	return fileSection(d.after, after)
}

func fileSection(row core.Record, side image) string {
	key := fileTarget(row)
	switch key.Kind {
	case "day":
		return key.ID
	case "candidate":
		if parent, ok := side.view.CandidateParent(key.ID); ok && fields.Date(parent.Data.String("date")) {
			return parent.Data.String("date")
		}
	case "item":
		if date := side.record(key).Data.String("date"); fields.Date(date) {
			return date
		}
	case "booking":
		return "bookings"
	}
	if row.Data.String("role") == "receipt" {
		return "ledger"
	}
	return "pages"
}

func (d difference) sharedLedger() bool {
	if d.key.Kind == "attachment" {
		return d.before.Data.String("role") == "receipt" && d.before.PrivateTo == "" ||
			d.after.Data.String("role") == "receipt" && d.after.PrivateTo == ""
	}
	return category[d.key.Kind] == "ledger" && d.content().PrivateTo == ""
}
