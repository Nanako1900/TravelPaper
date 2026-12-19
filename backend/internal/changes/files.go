package changes

import (
	"cmp"
	"maps"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// CanRestoreFiles reports whether replay will check file ownership, capacity,
// destination and attribution. History must otherwise leave attachments alone.
func (v *View) CanRestoreFiles() bool { return v.engine.guards["attachment"] != nil }

func primaryField(kind string) string {
	if kind == "day" {
		return "photo_id"
	}
	return "cover_photo_id"
}

// ClearPrimary releases an explicit selection via the parent's own replay
// guard before replacing files during a snapshot restore.
func (ed *Editor) ClearPrimary(key core.Key) (bool, error) {
	if !ed.CanRestoreFiles() || ed.engine.guards[key.Kind] == nil ||
		key.Kind != "book" && key.Kind != "day" && key.Kind != "item" {
		return false, &core.Error{Code: core.Forbidden}
	}
	row, ok := ed.Get(key.Kind, key.ID)
	if !ok || key.Kind == "book" && key.ID != ed.BookID {
		return false, &core.Error{Code: core.NotFound}
	}
	field := primaryField(key.Kind)
	if row.Data[field] == nil {
		return false, nil
	}
	next := row
	next.Data = maps.Clone(row.Data)
	next.Data[field] = nil
	_, err := ed.historical(&row, next, "update")
	return err == nil, err
}

// CreateAttachment adopts an already normalized object. Only this book
// can reuse it. The random key is never part of the exposed document.
func (ed *Editor) CreateAttachment(data core.Data, key, privateTo string) (core.Record, error) {
	digest := data.String("_digest")
	if !core.ValidID(key) || len(digest) != 64 {
		return core.Record{}, core.Invalid("file")
	}
	d := maps.Clone(data)
	d["_object"] = ed.objectKey(digest, key)
	return ed.Create("attachment", "", d, privateTo)
}

func (ed *Editor) objectKey(digest, fallback string) string {
	match := func(r core.Record) bool {
		return r.Kind == "attachment" && r.BookID == ed.BookID && r.Data.String("_digest") == digest && core.ValidID(r.Data.String("_object"))
	}
	// Tombstones and unapproved creations also own their file. Other
	// historical references cannot be used to resurrect a removed object.
	for _, r := range ed.image.Records {
		if match(r) {
			return r.Data.String("_object")
		}
	}
	for _, g := range ed.image.Groups {
		if g.Status != "held" || g.BookID != ed.BookID {
			continue
		}
		for _, op := range g.Pending {
			if op.Before == nil && match(op.After) {
				return op.After.Data.String("_object")
			}
		}
	}
	return fallback
}

// FileInbox is the only forward edit that can publish a private attachment.
// Visibility follows its destination. Payload and uploader stay unchanged.
func (ed *Editor) FileInbox(id string, version *int64, target core.Data) (core.Record, error) {
	current, err := ed.Check("attachment", id, version)
	if err != nil {
		return core.Record{}, err
	}
	if current.Data.String("role") != "inbox" {
		return core.Record{}, core.Rule("attachment_already_filed")
	}
	if current.PrivateTo != ed.Actor.UserID {
		return core.Record{}, &core.Error{Code: core.NotFound}
	}
	kind := target.String("type")
	dst, ok := ed.Get(kind, target.String("id"))
	if !isFileTarget(kind) || !ok {
		return core.Record{}, &core.Error{Code: core.NotFound}
	}
	next := current
	next.Data = maps.Clone(current.Data)
	next.PrivateTo = dst.PrivateTo
	next.Data["role"], next.Data["target"], next.Data["visibility"] = "voucher", target, "book"
	if kind == "expense" {
		next.Data["role"] = "receipt"
	}
	if next.PrivateTo != "" {
		next.Data["visibility"] = "private"
	}
	return ed.record(&current, next, "update")
}

func isFileTarget(kind string) bool {
	return kind == "expense" || kind == "booking" || kind == "item"
}

// Attached selects live, visible dependents without decoding every other
// file in the book for each row of the itinerary or ledger.
func (v *View) Attached(key core.Key) []core.Record {
	var rows []core.Record
	for _, r := range v.image.Records {
		if r.Kind != "attachment" || r.DeletedAt != nil || !v.visible(r) {
			continue
		}
		target := core.Object(r.Data["target"])
		if target.String("type") == key.Kind && target.String("id") == key.ID {
			rows = append(rows, core.Clone(r))
		}
	}
	slices.SortFunc(rows, func(a, b core.Record) int { return cmp.Compare(a.ID, b.ID) })
	return rows
}

// Delete dependents before their target so undo restores the target
// first. A selected cover is a forward reference and is restored last.
func (ed *Editor) deleteFiles(row core.Record) (core.Record, error) {
	files := ed.Attached(row.Key)
	if len(files) > 0 && row.Kind == "item" && row.Data["cover_photo_id"] != nil {
		data := maps.Clone(row.Data)
		data["cover_photo_id"] = nil
		updated, err := ed.Update(row, &row.Version, data)
		if err != nil {
			return core.Record{}, err
		}
		row = updated
	}
	for _, r := range files {
		if err := ed.Delete(r, &r.Version); err != nil {
			return core.Record{}, err
		}
	}
	return row, nil
}
