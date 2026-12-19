package history_test

import (
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func (f *trip) parent(t *testing.T, kind string) core.Key {
	t.Helper()
	key := core.Key{Kind: kind, ID: f.BookID}
	switch kind {
	case "item":
		key.ID = f.item(t, first, "雾川")
	case "day":
		key.ID = first
	}
	return key
}

func (f *trip) selectPhoto(t *testing.T, parent core.Key, photo string) changes.Result {
	t.Helper()
	cmd := changes.Command{Target: parent.ID, Version: number(f.row(parent.Kind, parent.ID).Version), Input: core.Data{"cover_photo_id": photo}}
	switch parent.Kind {
	case "item":
		cmd.Name = "patchItem"
	case "book":
		cmd.Name = "patchBook"
	case "day":
		cmd.Name, cmd.Input = "patchDay", core.Data{"photo_id": photo}
	}
	return f.run(t, f.Request(), cmd)
}

func (f *trip) checkPhoto(t *testing.T, parent core.Key, photo string) {
	t.Helper()
	field := "cover_photo_id"
	if parent.Kind == "day" {
		field = "photo_id"
	}
	row := f.row(parent.Kind, parent.ID)
	file := f.row("attachment", photo)
	if row.DeletedAt != nil || row.Data[field] != photo || file.DeletedAt != nil || file.Data["role"] != "photo" {
		t.Fatal("selected photo or parent missing")
	}
	same(t, file.Data["target"], target(parent.Kind, parent.ID))
}

func TestSnapshotRestoresRemovedItemWithExplicitPhotoLastAndCanUndo(t *testing.T) {
	f := fileTrip()
	empty := f.save(t)
	parent := f.parent(t, "item")
	dst := target(parent.Kind, parent.ID)
	photo := id(f.run(t, f.Request(), upload(dst, true)))
	file := id(f.run(t, f.Request(), upload(dst, false)))
	f.selectPhoto(t, parent, photo)
	src := f.save(t)
	f.run(t, f.peer, changes.Command{Name: "deleteItem", Target: parent.ID, Version: number(2)})
	restored := f.run(t, f.Request(), restoreVersion(src))
	checkRestore(t, restored, 3)
	ops := f.Image.Groups[restored.GroupID].Ops
	if len(ops) != 4 || ops[0].After.Key != parent || ops[0].After.Data["cover_photo_id"] != nil ||
		ops[1].After.Kind != "attachment" || ops[2].After.Kind != "attachment" || ops[3].After.Data["cover_photo_id"] != photo ||
		f.row("attachment", file).DeletedAt != nil || len(f.Image.Trash) != 0 {
		t.Fatal("parent, files and selection were not restored in dependency order")
	}
	f.checkPhoto(t, parent, photo)
	same(t, f.diff(t, f.Actor, src, "", false)["sections"], []core.Data{})
	checkRestore(t, f.run(t, f.Request(), restoreVersion(src)), 0)
	checkRestore(t, f.run(t, f.Request(), restoreGroup(restored.GroupID)), 4)
	same(t, f.diff(t, f.Actor, empty, "", false)["sections"], []core.Data{})
	checkRestore(t, f.run(t, f.Request(), restoreVersion(src)), 3)
	cleared := f.run(t, f.Request(), restoreVersion(empty))
	checkRestore(t, cleared, 3)
	operations := f.Image.Groups[cleared.GroupID].Ops
	if len(operations) != 4 || operations[0].After.Key != parent || operations[0].After.Data["cover_photo_id"] != nil ||
		operations[3].After.Key != parent || operations[3].After.DeletedAt == nil || len(f.Image.Trash) != 3 {
		t.Fatal("selection was not cleared before removing files and parent")
	}
	checkRestore(t, f.run(t, f.Request(), restoreGroup(cleared.GroupID)), 4)
	f.checkPhoto(t, parent, photo)
}

func TestSnapshotReplacesSelectedPhotoAtCapacityAndUndoReselectsIt(t *testing.T) {
	for _, kind := range []string{"item", "day", "book"} {
		t.Run(kind, func(t *testing.T) {
			f := fileTrip()
			parent := f.parent(t, kind)
			dst := target(kind, parent.ID)
			old := id(f.run(t, f.Request(), upload(dst, true)))
			for range 5 {
				f.run(t, f.Request(), upload(dst, true))
			}
			f.selectPhoto(t, parent, old)
			src := f.save(t)
			f.run(t, f.peer, changes.Command{Name: "removePhoto", Target: old, Version: number(1)})
			fresh := id(f.run(t, f.peer, upload(dst, true)))
			f.selectPhoto(t, parent, fresh)
			now := f.save(t)
			checkRestore(t, f.run(t, f.Request(), single(src, "attachment", old, 0)), 0, skipped("attachment", old, "conflict"))
			checkRestore(t, f.run(t, f.Request(), single(src, "attachment", fresh, 1)), 0, skipped("attachment", fresh, "referenced"))
			restored := f.run(t, f.peer, restoreVersion(src, "itinerary"))
			checkRestore(t, restored, 3)
			ops := f.Image.Groups[restored.GroupID].Ops
			if len(ops) != 4 || ops[0].After.Key != parent || ops[1].After.ID != fresh || ops[1].After.DeletedAt == nil ||
				ops[2].After.ID != old || ops[2].After.DeletedAt != nil || ops[3].After.Key != parent {
				t.Fatal("selected photo swap did not release capacity before restore")
			}
			f.checkPhoto(t, parent, old)
			same(t, f.diff(t, f.Actor, src, "", false)["sections"], []core.Data{})
			checkRestore(t, f.run(t, f.Request(), restoreGroup(restored.GroupID)), 4)
			f.checkPhoto(t, parent, fresh)
			same(t, f.diff(t, f.Actor, now, "", false)["sections"], []core.Data{})
		})
	}
}

func TestRestoreOnlyBookCoverNeverRevertsSettings(t *testing.T) {
	f := fileTrip()
	book := f.parent(t, "book")
	dst := target("book", f.BookID)
	old := id(f.run(t, f.Request(), upload(dst, true)))
	next := id(f.run(t, f.Request(), upload(dst, true)))
	f.selectPhoto(t, book, old)
	src := f.save(t)
	mixed := f.run(t, f.peer, changes.Command{Name: "patchBook", Target: f.BookID, Version: number(2), Input: core.Data{"title": "星原", "cover_photo_id": next}})
	f.reject(t, f.Request(), restoreGroup(mixed.GroupID), core.RuleViolation, "not_applied")
	checkRestore(t, f.run(t, f.Request(), restoreVersion(src, "pages")), 0)
	f.checkPhoto(t, book, next)
	result := f.run(t, f.Request(), restoreVersion(src, "itinerary"))
	checkRestore(t, result, 1)
	f.checkPhoto(t, book, old)
	checkRestore(t, f.run(t, f.Request(), restoreVersion(src)), 0)
	checkRestore(t, f.run(t, f.Request(), restoreGroup(result.GroupID)), 1)
	f.checkPhoto(t, book, next)
	if f.row("book", f.BookID).Data["title"] != "星原" {
		t.Fatal("restoring a cover changed settings")
	}
	deleted := f.run(t, f.Request(), changes.Command{Name: "removePhoto", Target: next, Version: number(1)})
	checkRestore(t, f.run(t, f.Request(), restoreGroup(deleted.GroupID)), 2)
	f.checkPhoto(t, book, next)
}

func TestSnapshotCanClearExplicitBookCoverWithoutDeletingPhotos(t *testing.T) {
	f := fileTrip()
	book := f.parent(t, "book")
	dst := target("book", f.BookID)
	f.run(t, f.Request(), upload(dst, true))
	next := id(f.run(t, f.Request(), upload(dst, true)))
	src := f.save(t)
	f.selectPhoto(t, book, next)
	result := f.run(t, f.Request(), restoreVersion(src))
	checkRestore(t, result, 1)
	if f.row("book", f.BookID).Data["cover_photo_id"] != nil || len(f.Image.Trash) != 0 {
		t.Fatal("implicit cover did not return or a file was removed")
	}
	undo := f.run(t, f.Request(), restoreGroup(result.GroupID))
	checkRestore(t, undo, 1)
	f.checkPhoto(t, book, next)
	checkRestore(t, f.run(t, f.Request(), restoreGroup(undo.GroupID)), 1)
	if f.row("book", f.BookID).Data["cover_photo_id"] != nil || len(f.Image.Trash) != 0 {
		t.Fatal("reversing the first explicit selection should return to implicit selection")
	}
}

func TestExpiredSelectedPhotoKeepsSurvivingSelectionWithoutExtraWrites(t *testing.T) {
	for _, kind := range []string{"item", "day", "book"} {
		t.Run(kind, func(t *testing.T) {
			f := fileTrip()
			parent := f.parent(t, kind)
			dst := target(kind, parent.ID)
			old := id(f.run(t, f.Request(), upload(dst, true)))
			next := id(f.run(t, f.Request(), upload(dst, true)))
			f.selectPhoto(t, parent, old)
			src := f.save(t)
			f.run(t, f.Request(), changes.Command{Name: "removePhoto", Target: old, Version: number(1)})
			f.selectPhoto(t, parent, next)
			f.Now = f.Now.Add(30 * 24 * time.Hour)
			version, groups, snaps := f.row(kind, parent.ID).Version, len(f.Image.Groups), len(f.Image.Snapshots)
			checkRestore(t, f.run(t, f.Request(), restoreVersion(src)), 0, skipped("attachment", old, "referenced"))
			f.checkPhoto(t, parent, next)
			if len(f.Image.Groups) != groups || len(f.Image.Snapshots) != snaps || f.row(kind, parent.ID).Version != version {
				t.Fatal("failed selection caused transient edits")
			}
		})
	}
}

func TestGuardFailureAfterClearingPhotoRollsBackEntireRestore(t *testing.T) {
	f := fileTrip()
	parent := f.parent(t, "item")
	src := f.save(t)
	photo := id(f.run(t, f.Request(), upload(target("item", parent.ID), true)))
	f.selectPhoto(t, parent, photo)
	// Simulate a persisted attachment whose object no longer passes replay
	// validation. Clearing its parent selection must not be committed alone.
	row := f.row("attachment", photo)
	row.Data["_object"] = ".."
	groups, snaps := len(f.Image.Groups), len(f.Image.Snapshots)
	f.reject(t, f.Request(), restoreVersion(src), core.Forbidden, "")
	f.checkPhoto(t, parent, photo)
	if f.row("item", parent.ID).Version != 2 || len(f.Image.Groups) != groups || len(f.Image.Snapshots) != snaps || len(f.Image.Trash) != 0 {
		t.Fatal("partial photo removal committed")
	}
}

func TestExpiredPhotoRestoresParentTitleWithoutLosingRetainedSelection(t *testing.T) {
	for _, kind := range []string{"day", "item"} {
		t.Run(kind, func(t *testing.T) {
			f := fileTrip()
			parent := f.parent(t, kind)
			patch := "patchItem"
			if kind == "day" {
				patch = "patchDay"
				f.run(t, f.Request(), changes.Command{Name: patch, Target: parent.ID, Version: number(0), Input: core.Data{"title": "雾川"}})
			}
			dst := target(kind, parent.ID)
			old := id(f.run(t, f.Request(), upload(dst, true)))
			// Keep two alternatives in both images. The selected one is not
			// the oldest, so implicit fallback would select the wrong file.
			f.run(t, f.Request(), upload(dst, true))
			keep := id(f.run(t, f.Request(), upload(dst, true)))
			f.selectPhoto(t, parent, old)
			src := f.save(t)
			f.run(t, f.Request(), changes.Command{Name: "removePhoto", Target: old, Version: number(1)})
			f.selectPhoto(t, parent, keep)
			f.run(t, f.Request(), changes.Command{Name: patch, Target: parent.ID, Version: number(4), Input: core.Data{"title": "星原"}})
			f.Now = f.Now.Add(30 * 24 * time.Hour)
			restored := f.run(t, f.Request(), restoreVersion(src))
			checkRestore(t, restored, 1, skipped("attachment", old, "referenced"))
			f.checkPhoto(t, parent, keep)
			if f.row(kind, parent.ID).Data["title"] != "雾川" || f.row(kind, parent.ID).Version != 6 {
				t.Fatal("expected a single edit restoring the title")
			}
			same(t, f.Image.Groups[restored.GroupID].Ops[0].Fields, []core.Data{{"name": "title", "before": "星原", "after": "雾川"}})
			checkRestore(t, f.run(t, f.Request(), restoreGroup(restored.GroupID)), 1)
			f.checkPhoto(t, parent, keep)
			if f.row(kind, parent.ID).Data["title"] != "星原" {
				t.Fatal("undo lost the later title")
			}
		})
	}
}

func TestRestoreUsesSnapshotItemTypeBeforeReplayingRestrictedPhoto(t *testing.T) {
	f := fileTrip()
	parent := f.parent(t, "item")
	cmd := upload(target("item", parent.ID), true)
	core.Object(cmd.Input["photo"])["origin"] = "ai_generated"
	photo := id(f.run(t, f.Request(), cmd))
	f.selectPhoto(t, parent, photo)
	src := f.save(t)
	f.run(t, f.Request(), changes.Command{Name: "removePhoto", Target: photo, Version: number(1)})
	f.run(t, f.Request(), changes.Command{Name: "patchItem", Target: parent.ID, Version: number(3), Input: core.Data{"type": "sight"}})
	checkRestore(t, f.run(t, f.Request(), single(src, "attachment", photo, 0)), 0, skipped("attachment", photo, "conflict"))
	restored := f.run(t, f.Request(), restoreVersion(src))
	checkRestore(t, restored, 2)
	ops := f.Image.Groups[restored.GroupID].Ops
	if len(ops) != 3 || ops[0].After.Data["type"] != "other" || ops[1].After.ID != photo || ops[2].After.Data["cover_photo_id"] != photo {
		t.Fatal("photo applied before restoring the compatible item type")
	}
	f.checkPhoto(t, parent, photo)
}
