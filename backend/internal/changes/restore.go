package changes

import (
	"maps"
	"reflect"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Source identifies a public, attributable operation without exposing the
// saved data or account ID. A private group never becomes a highlight.
type Source struct {
	GroupID string
	Actor   core.Data
	Summary *string
	At      time.Time
}

// CanReadHistory protects an old public image when a record has since
// become private. Both sides must still pass their own visibility checks.
func (v *View) CanReadHistory(key core.Key) bool {
	current, exists := v.image.Records[key]
	return !exists || v.visible(current)
}

// Revision also counts a deletion, which has no live entity to project.
func (v *View) Revision(key core.Key) int64 {
	if row, ok := v.image.Records[key]; ok && v.visible(row) {
		return row.Version
	}
	return 0
}

// DeletionBefore resolves a missing row in a saved image whose tombstone
// expired. Find the final revision first, including private edits and restores.
// An automatic snapshot is the before-image of the write at the same instant.
func (v *View) DeletionBefore(key core.Key, cutoff time.Time) Source {
	var version int64
	var deleted bool
	for _, g := range v.image.Groups {
		if g.BookID != v.BookID {
			continue
		}
		for _, op := range g.Ops {
			r := op.After
			if r.Key == key && r.Version > version && r.UpdatedAt.Before(cutoff) {
				version = r.Version
				deleted = op.Action == "delete" && r.DeletedAt != nil
			}
		}
	}
	if !deleted {
		return Source{}
	}
	// Origin checks both images and the current owner of this exact version.
	src, _ := v.Origin(key, version)
	return src
}

// Origin looks up the version on the destination side of a difference.
// Version zero falls back to the latest operation for a purged tombstone.
func (v *View) Origin(key core.Key, version int64) (Source, bool) {
	if r, ok := v.image.Records[key]; ok && !v.visible(r) {
		return Source{}, false
	}
	g := v.image.Sources[key]
	var best int64
	var at time.Time
	j := v.journal()
	for _, candidate := range v.image.Groups {
		for _, op := range candidate.Ops {
			row := op.After
			if row.Key == key && row.Version > best && (version == 0 || row.Version == version) {
				best = row.Version
				if !j.Visible(op) {
					g = nil
					continue
				}
				g = candidate
				at = row.UpdatedAt
			}
		}
	}
	if g == nil || g.BookID != v.BookID {
		return Source{}, false
	}
	if at.IsZero() {
		at = g.UpdatedAt
	}
	a := core.Data{"member_id": g.MemberID, "via": string(g.Via), "ai_connection_id": nil, "client_name": nil}
	var summary *string
	if g.Via == core.MCP {
		a["ai_connection_id"] = g.ConnectionID
		a["client_name"] = g.ClientName
		summary = core.Clone(g.Summary)
		for _, op := range g.Ops {
			if !j.Visible(op) || op.After.PrivateTo != "" || op.Before != nil && op.Before.PrivateTo != "" {
				summary = nil
				break
			}
		}
	}
	return Source{GroupID: g.ID, Actor: a, Summary: summary, At: at}, true
}

// GroupID identifies the transaction's prospective group. A command with
// no operations must not return this ID.
func (ed *Editor) GroupID() string { return ed.group.ID }

// ReverseOps applies the same guarded, conflict-aware inverse as activity.
// A nil selection means all visible operations.
func (ed *Editor) ReverseOps(id string, opIDs []string) (Result, error) {
	c := Command{Name: "restoreDifference", Target: id}
	if opIDs != nil {
		c.Input = core.Data{"op_ids": opIDs}
	}
	return revert(ed, c)
}

// RestoreRecord takes data only from a visible snapshot in this book.
// Callers select a key or a single top-level field, never a new value.
func (ed *Editor) RestoreRecord(id string, key core.Key, field string) (bool, error) {
	return ed.restoreRecord(id, key, field, false)
}

// RestoreWithoutPhoto breaks the cycle between a restored parent and its
// selected photo. Keep a live parent's current choice until the old file
// is available. Never carry a deleted parent's stale forward reference.
func (ed *Editor) RestoreWithoutPhoto(id string, key core.Key) (bool, error) {
	if (key.Kind != "item" && key.Kind != "day") || !ed.CanRestoreFiles() || ed.engine.guards[key.Kind] == nil {
		return false, &core.Error{Code: core.Forbidden}
	}
	return ed.restoreRecord(id, key, "", true)
}

func (ed *Editor) restoreRecord(id string, key core.Key, field string, withoutPhoto bool) (bool, error) {
	switch key.Kind {
	case "day", "item", "leg", "booking", "expense", "rate", "transfer", "page", "journal", "attachment":
	case "book":
		// An itinerary restore may select this book's cover only. Settings,
		// consent and archive state are never copied from a snapshot.
		if key.ID != ed.BookID || field != "cover_photo_id" || !ed.CanRestoreFiles() {
			return false, core.Invalid("entity")
		}
	default:
		return false, core.Invalid("entity")
	}
	if strings.HasPrefix(field, "_") {
		return false, core.Invalid("field")
	}
	snap, err := ed.Snapshot(id)
	if err != nil {
		return false, err
	}
	row, exists := ed.image.Records[key]
	old, found := snap.View.image.Records[key]
	if exists && !ed.visible(row) || found && !ed.visible(old) {
		return false, &core.Error{Code: core.NotFound}
	}
	if key.Kind == "attachment" {
		// Restoring a filing also restores its ownership. Never splice a
		// private role into a public document or the other way around.
		if field != "" && field != "role" {
			return false, core.Invalid("field")
		}
		field = ""
	}
	present, want := exists && row.DeletedAt == nil, found && old.DeletedAt == nil
	if !present && !want {
		return false, nil
	}
	if field != "" && (!present || !want && key.Kind != "day") {
		return false, core.Invalid("field")
	}
	if key.Kind == "transfer" && (row.Data.String("status") == "confirmed" || old.Data.String("status") == "confirmed") {
		return false, &core.Error{Code: core.HumanOnly}
	}
	if key.Kind == "journal" && (present && row.Data.String("member_id") != ed.Actor.MemberID || want && old.Data.String("member_id") != ed.Actor.MemberID) {
		return false, &core.Error{Code: core.Forbidden}
	}
	purged := false
	if !exists {
		row, exists = ed.previousDeletion(key)
		if !exists {
			return false, &core.Error{Code: core.NotFound}
		}
		purged = true
	}
	next := row
	action := "update"
	switch {
	case !want && key.Kind == "day":
		next.Data = core.Data{"title": nil, "photo_id": nil, "city": nil}
		if field != "" {
			if _, ok := next.Data[field]; !ok {
				return false, core.Invalid("field")
			}
			next.Data = maps.Clone(row.Data)
			next.Data[field] = nil
		}
	case !want:
		action = "delete"
		next.DeletedAt = &ed.Now
	case key.Kind == "item" && field == "booking_requested" && old.Data[field] == nil:
		// No entry means no explicit request, including pre-guidance versions.
		next.Data = maps.Clone(row.Data)
		delete(next.Data, field)
	case field != "":
		value, known := old.Data[field]
		if !known && (key.Kind != "leg" || field != "line") {
			return false, core.Invalid("field")
		}
		next.Data = maps.Clone(row.Data)
		next.Data[field] = value
		if key.Kind == "booking" && field == "item_id" {
			// The decision is part of the link, never a separately editable field.
			delete(next.Data, "_candidate_id")
			if id := old.Data.String("_candidate_id"); id != "" {
				next.Data["_candidate_id"] = id
			}
		}
	default:
		next.Data = restoredData(row, old, withoutPhoto)
		if key.Kind == "attachment" {
			next.PrivateTo = old.PrivateTo
		}
		if !present {
			action = "create"
			next.DeletedAt = nil
		}
	}
	if action == "update" {
		if reflect.DeepEqual(row.Data, next.Data) {
			return false, nil
		}
		if key.Kind == "item" && (row.Data.String("date") != next.Data.String("date") || row.Data.String("sort") != next.Data.String("sort")) {
			action = "move"
		}
	}
	if ed.retracted == nil {
		ed.retracted = make(map[core.Key]bool)
	}
	ed.fromSnapshot = true
	_, err = ed.historical(&row, next, action)
	ed.fromSnapshot = false
	if err != nil {
		return false, err
	}
	if purged {
		ed.recreate(row)
	}
	ed.retracted[key] = next.DeletedAt != nil
	return true, nil
}

func restoredData(row, old core.Record, withoutPhoto bool) core.Data {
	data := maps.Clone(old.Data)
	if withoutPhoto {
		name := primaryField(row.Kind)
		data[name] = nil
		// An explicit photo on a different choice cannot be carried across
		// while we restore the old candidate and then its deleted photos.
		if row.DeletedAt == nil && row.Data.String("chosen_candidate_id") == old.Data.String("chosen_candidate_id") {
			data[name] = row.Data[name]
		}
	}
	delete(data, "_restored_from")
	if trash := row.Data.String("_restored_from"); trash != "" {
		data["_restored_from"] = trash
	}
	return data
}

func (ed *Editor) recreate(deletion core.Record) {
	if ed.delta.Recreate == nil {
		ed.delta.Recreate = make(map[core.Key]int64)
	}
	ed.delta.Recreate[deletion.Key] = deletion.Version + 1
}

// An old manual version can outlive trash. Preserve the previous version
// sequence so an ancient If-Match cannot edit a restored row.
func (ed *Editor) previousDeletion(key core.Key) (core.Record, bool) {
	// Snapshots contain references only. Cleanup releases the object
	// after the trash deadline, even if a named snapshot survives.
	if key.Kind == "attachment" {
		return core.Record{}, false
	}
	var last core.Record
	for _, g := range ed.image.Groups {
		for _, op := range g.Ops {
			if r := op.After; r.Key == key && r.Version > last.Version {
				last = r
			}
		}
	}
	return last, last.Version > 0 && last.DeletedAt != nil && ed.visible(last)
}
