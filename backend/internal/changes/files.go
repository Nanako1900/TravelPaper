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

// PrimaryField names the selected photo in both live and historical records.
func PrimaryField(kind string) string {
	if kind == "day" {
		return "photo_id"
	}
	return "cover_photo_id"
}

// MissingPrimary identifies a saved selection that must wait for its
// attachment. Single restores and moves of connected items share this rule.
func (v *View) MissingPrimary(parent core.Record) bool {
	id := parent.Data.String(PrimaryField(parent.Kind))
	if id == "" || !v.CanRestoreFiles() {
		return false
	}
	_, live := v.Get("attachment", id)
	return !live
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
	field := PrimaryField(key.Kind)
	if row.Data[field] == nil {
		return false, nil
	}
	next := row
	next.Data = maps.Clone(row.Data)
	next.Data[field] = nil
	_, err := ed.historical(&row, next, "update")
	return err == nil, err
}

// NeedObject aborts the transaction before a write. The upload service can
// then verify a duplicate or store new bytes without holding the book lock.
type NeedObject struct {
	Key       string // object to check, possibly a duplicate
	UploadKey string // identifies the upload within an atomic batch
}

func (*NeedObject) Error() string { return "file object needs verification" }

// CreateAttachment adopts an already normalized object. Every retry
// rechecks that this book still has a reference to the candidate.
func (ed *Editor) CreateAttachment(data core.Data, upload Command, privateTo string) (core.Record, error) {
	digest := data.String("_digest")
	if !core.ValidID(upload.ObjectKey) || len(digest) != 64 {
		return core.Record{}, core.Invalid("file")
	}
	key := ed.objectKey(digest, upload)
	if !upload.ObjectChecks[key] {
		return core.Record{}, &NeedObject{Key: key, UploadKey: upload.ObjectKey}
	}
	d := maps.Clone(data)
	d["_object"] = key
	r, err := ed.Create("attachment", "", d, privateTo)
	if err == nil {
		size, _ := core.Int64(d["size"]) // validated by the upload command
		ed.delta.UploadBytes += size
	}
	return r, err
}

const maxObjectChecks = 4

func (ed *Editor) objectKey(digest string, upload Command) string {
	var verified, candidate string
	consider := func(r core.Record) {
		if r.Kind != "attachment" || r.BookID != ed.BookID || r.Data.String("_digest") != digest {
			return
		}
		key := r.Data.String("_object")
		if !core.ValidID(key) {
			return
		}
		// Prefer a verified duplicate. Otherwise check the newest UUIDv7
		// first. Bound the number of external reads even after disk loss.
		if usable, checked := upload.ObjectChecks[key]; checked {
			if usable {
				verified = max(verified, key)
			}
		} else if len(upload.ObjectChecks) < maxObjectChecks {
			candidate = max(candidate, key)
		}
	}
	// Tombstones and unapproved creations also own their file. Other
	// historical references cannot be used to resurrect a removed object.
	for _, r := range ed.image.Records {
		consider(r)
	}
	for _, g := range ed.image.Groups {
		if g.Status != "held" || g.BookID != ed.BookID {
			continue
		}
		for _, op := range g.Pending {
			if op.Before == nil {
				consider(op.After)
			}
		}
	}
	return cmp.Or(verified, candidate, upload.ObjectKey)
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
	if row.Kind == "item" {
		candidates, _ := row.Data["candidates"].([]any)
		for _, raw := range candidates {
			files = append(files, ed.Attached(core.Key{Kind: "candidate", ID: core.Object(raw).String("id")})...)
		}
	}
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

// CandidateParent resolves a nested photo target only within this book.
// A duplicate identifier would make its ownership ambiguous, so fail closed.
func (v *View) CandidateParent(id string) (core.Record, bool) {
	var found core.Record
	if !core.ValidID(id) {
		return found, false
	}
	for _, r := range v.image.Records {
		if r.Kind != "item" || r.DeletedAt != nil || r.PrivateTo != "" || !v.visible(r) {
			continue
		}
		rows, _ := r.Data["candidates"].([]any)
		for _, raw := range rows {
			if core.Object(raw).String("id") == id {
				if found.ID != "" {
					return core.Record{}, false
				}
				found = r
			}
		}
	}
	if found.ID == "" {
		return core.Record{}, false
	}
	return core.Clone(found), true
}
