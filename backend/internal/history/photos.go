package history

import (
	"cmp"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func primary(kind string) string {
	if kind == "day" {
		return "photo_id"
	}
	return "cover_photo_id"
}

// A parent must exist before its files, but can only select a live photo
// of its own. Split just the selections that cannot be made immediately.
func (r *restoration) applySnapshot(d difference) (string, error) {
	if r.ed.CanRestoreFiles() {
		switch d.key.Kind {
		case "attachment":
			if d.before.ID == "" && d.after.Data.String("role") == "photo" {
				return r.removePhoto(d)
			}
		case "item", "day":
			if r.ed.MissingPrimary(d.before) {
				return r.deferPhoto(d)
			}
		}
	}
	return r.apply(d, "")
}

func (r *restoration) removePhoto(d difference) (string, error) {
	parent := fileTarget(d.after)
	current, _ := r.ed.Get(parent.Kind, parent.ID)
	if parent.Kind == "candidate" {
		current, _ = r.ed.CandidateParent(parent.ID)
		parent = current.Key
	}
	if current.Data.String(primary(parent.Kind)) != d.key.ID {
		return r.apply(d, "")
	}
	cleared, err := r.ed.ClearPrimary(parent)
	if err != nil {
		return skipReason(err)
	}
	// A failure after clearing the selection must abort the transaction
	// instead of leaving a surviving photo unexpectedly unselected.
	removed, err := r.ed.RestoreRecord(r.source, d.key, "")
	if err != nil {
		return "", err
	}
	if cleared {
		r.count(parent)
	}
	if removed {
		r.count(d.key)
	}
	return "", nil
}

func (r *restoration) deferPhoto(d difference) (string, error) {
	// Restore other metadata while retaining a surviving selection. Only
	// switch it after the snapshot photo has actually been recovered.
	changed, err := r.ed.RestoreWithoutPhoto(r.source, d.key)
	if err != nil {
		return skipReason(err)
	}
	if changed {
		r.count(d.key)
	}
	r.photos = append(r.photos, d.key)
	return "", nil
}

func (r *restoration) selectPhotos(snapshot *changes.View) error {
	// A book is not a history entity. Only its explicit cover participates
	// in itinerary restore, never its settings or lifecycle.
	if book := snapshot.Book(); book.ID != "" && book.Data.String("cover_photo_id") != r.ed.Book().Data.String("cover_photo_id") {
		r.photos = append(r.photos, book.Key)
	}
	for _, key := range r.photos {
		field := primary(key.Kind)
		before, _ := snapshot.Get(key.Kind, key.ID)
		after, _ := r.ed.Get(key.Kind, key.ID)
		file := core.Key{Kind: "attachment", ID: cmp.Or(before.Data.String(field), after.Data.String(field))}
		if !readable(snapshot, file) || !readable(r.ed.View, file) || slices.ContainsFunc(r.skipped, func(s core.Data) bool {
			return s["entity"] == file.Kind && s["entity_id"] == file.ID
		}) {
			continue
		}
		ok, err := r.ed.RestoreRecord(r.source, key, field)
		if err != nil {
			reason, fatal := skipReason(err)
			if fatal != nil {
				return fatal
			}
			r.skip(file, reason)
		} else if ok {
			r.count(key)
		}
	}
	return nil
}
