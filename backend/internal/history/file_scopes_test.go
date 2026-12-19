package history_test

import (
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestSnapshotFilesFollowSelectedTargetsAndLeaveInboxesAlone(t *testing.T) {
	f := fileTrip()
	item := f.item(t, first, "雾川")
	booking := id(f.run(t, f.Request(), changes.Command{Name: "createBooking", Input: core.Data{"title": "星原"}}))
	expense := id(f.run(t, f.Request(), purchase(200, "CNY")))
	earlier := id(f.run(t, f.Request(), upload(nil, false)))
	src := f.save(t)
	f.run(t, f.Request(), changes.Command{Name: "deleteAttachment", Target: earlier, Version: number(1)})
	inbox := id(f.run(t, f.Request(), upload(nil, false)))
	other := id(f.run(t, f.peer, upload(nil, false)))
	book := id(f.run(t, f.Request(), upload(target("book", f.BookID), true)))
	day := id(f.run(t, f.Request(), upload(target("day", second), true)))
	picture := id(f.run(t, f.Request(), upload(target("item", item), true)))
	itemFile := id(f.run(t, f.Request(), upload(target("item", item), false)))
	bookingFile := id(f.run(t, f.Request(), upload(target("booking", booking), false)))
	receipt := id(f.run(t, f.Request(), upload(target("expense", expense), false)))
	checkRestore(t, f.run(t, f.Request(), restoreVersion(src, "pages")), 0)
	checkRestore(t, f.run(t, f.Request(), restoreVersion(src, "bookings")), 1)
	if f.row("attachment", bookingFile).DeletedAt == nil {
		t.Fatal("booking scope missed its voucher")
	}
	checkRestore(t, f.run(t, f.Request(), restoreVersion(src)), 4)
	for _, key := range []string{book, day, picture, itemFile} {
		if f.row("attachment", key).DeletedAt == nil {
			t.Fatal("itinerary scope missed a file")
		}
	}
	if f.row("attachment", receipt).DeletedAt != nil {
		t.Fatal("default restoration changed ledger receipt")
	}
	checkRestore(t, f.run(t, f.Request(), restoreVersion(src, "ledger")), 1)
	if f.row("attachment", receipt).DeletedAt == nil || f.row("attachment", earlier).DeletedAt == nil ||
		f.row("attachment", inbox).DeletedAt != nil || f.row("attachment", other).DeletedAt != nil {
		t.Fatal("ledger scope missed a receipt or changed an inbox")
	}
}

func TestSnapshotFilingRequiresEveryAffectedScope(t *testing.T) {
	f := fileTrip()
	item := target("item", f.item(t, first, "雾川"))
	expense := target("expense", id(f.run(t, f.Request(), purchase(200, "CNY"))))
	key := id(f.run(t, f.Request(), upload(nil, false)))
	inbox := f.save(t)
	f.run(t, f.Request(), fileInbox(key, 1, expense))
	receipt := f.save(t)
	checkRestore(t, f.run(t, f.Request(), restoreVersion(inbox)), 0)
	checkRestore(t, f.run(t, f.Request(), restoreVersion(inbox, "ledger")), 1)
	f.assertInbox(t, key, 3)
	f.run(t, f.Request(), fileInbox(key, 3, item))
	voucher := f.save(t)
	for _, src := range []string{receipt, voucher} {
		for _, cmd := range []changes.Command{restoreVersion(src), restoreVersion(src, "ledger")} {
			checkRestore(t, f.run(t, f.Request(), cmd), 0)
		}
		checkRestore(t, f.run(t, f.Request(), restoreVersion(src, "itinerary", "ledger")), 1)
		same(t, f.diff(t, f.Actor, src, "", false)["sections"], []core.Data{})
	}
	checkRestore(t, f.run(t, f.Request(), restoreVersion(inbox)), 1)
	f.assertInbox(t, key, 7)
	checkRestore(t, f.run(t, f.Request(), restoreVersion(receipt)), 0)
	checkRestore(t, f.run(t, f.Request(), restoreVersion(receipt, "ledger")), 1)
	same(t, f.row("attachment", key).Data["target"], expense)
}

func TestSnapshotRestoresTargetsBeforeFilesAndRemovesFilesFirst(t *testing.T) {
	for _, kind := range []string{"item", "booking", "expense"} {
		t.Run(kind, func(t *testing.T) {
			f := fileTrip()
			empty := f.save(t)
			var parent, scope string
			switch kind {
			case "item":
				parent, scope = f.item(t, first, "雾川"), "itinerary"
			case "booking":
				parent, scope = id(f.run(t, f.Request(), changes.Command{Name: "createBooking", Input: core.Data{"title": "星原"}})), "bookings"
			case "expense":
				parent, scope = id(f.run(t, f.Request(), purchase(200, "CNY"))), "ledger"
			}
			key := id(f.run(t, f.Request(), upload(target(kind, parent), false)))
			src := f.save(t)
			checkRestore(t, f.run(t, f.Request(), single(empty, kind, parent, 1)), 0, skipped(kind, parent, "referenced"))
			removed := f.run(t, f.Request(), restoreVersion(empty, scope))
			checkRestore(t, removed, 2)
			before := f.Image.Groups[removed.GroupID].Ops
			if len(before) != 2 || before[0].After.ID != key || before[1].After.ID != parent || len(f.Image.Trash) != 2 {
				t.Fatal("target was not removed after the file")
			}
			checkRestore(t, f.run(t, f.Request(), single(src, "attachment", key, 0)), 0, skipped("attachment", key, "referenced"))
			added := f.run(t, f.Request(), restoreVersion(src, scope))
			checkRestore(t, added, 2)
			after := f.Image.Groups[added.GroupID].Ops
			if len(after) != 2 || after[0].After.ID != parent || after[1].After.ID != key || len(f.Image.Trash) != 0 {
				t.Fatal("file did not follow its restored target")
			}
			same(t, f.diff(t, f.Actor, src, "", false)["sections"], []core.Data{})
			checkRestore(t, f.run(t, f.Request(), restoreGroup(added.GroupID)), 2)
			if f.row(kind, parent).DeletedAt == nil || f.row("attachment", key).DeletedAt == nil {
				t.Fatal("restore was not reversible")
			}
		})
	}
}

func TestRestoreDeletedFileUsesZeroVersionAndOriginalTrashLineage(t *testing.T) {
	f := fileTrip()
	key := id(f.run(t, f.Request(), upload(target("day", first), true)))
	before := f.row("attachment", key)
	src := f.save(t)
	f.run(t, f.peer, changes.Command{Name: "removePhoto", Target: key, Version: number(1)})
	stale := f.reject(t, f.Request(), single(src, "attachment", key, 1), core.VersionConflict, "")
	same(t, stale, core.Data{"entity": "attachment", "entity_id": key, "version": 0, "updated_by_member_id": nil, "fields": []core.Data{}, "date": nil})
	cmd := single(src, "attachment", key, 0)
	cmd.Input["field"] = "role"
	f.Now = f.Now.Add(30*24*time.Hour - 2*time.Second)
	restored := f.run(t, f.Request(), cmd)
	checkRestore(t, restored, 1)
	row := f.row("attachment", key)
	if row.Version != 3 || row.DeletedAt != nil || row.Data["_object"] != before.Data["_object"] || row.Data["_digest"] != before.Data["_digest"] ||
		!core.ValidID(row.Data.String("_restored_from")) || len(f.Image.Trash) != 0 {
		t.Fatal("file identity or version not preserved")
	}
	checkRestore(t, f.run(t, f.Request(), restoreGroup(restored.GroupID)), 1)
	if f.row("attachment", key).DeletedAt == nil || len(f.Image.Trash) != 1 {
		t.Fatal("undo did not return file to trash")
	}
}

func TestExpiredAndPurgedFilesStayRemovedInEveryHistoryMode(t *testing.T) {
	for _, mode := range []string{"deadline", "purged", "held"} {
		t.Run(mode, func(t *testing.T) {
			f := fileTrip()
			key := id(f.run(t, f.Request(), upload(target("day", first), true)))
			src := f.save(t)
			removed := f.run(t, f.Request(), changes.Command{Name: "removePhoto", Target: key, Version: number(1)})
			cmd := single(src, "attachment", key, 0)
			if mode == "held" {
				f.ai.Actor.Connection.HoldChanges = true
				held := f.run(t, f.ai, cmd)
				if held.Status != 202 {
					t.Fatal("expected held restore")
				}
				op := f.Image.Groups[held.GroupID].Pending[0].ID
				f.Now = f.Now.Add(30 * 24 * time.Hour)
				res := f.run(t, f.Request(), changes.Command{Name: "confirmChangeSet", Target: held.GroupID})
				same(t, core.Object(res.Body)["skipped"], []core.Data{{"op_id": op, "reason": "changed_since", "outcome": "skipped"}})
			} else {
				f.Now = f.Now.Add(30*24*time.Hour - time.Second)
				if mode == "purged" {
					delete(f.Image.Records, core.Key{Kind: "attachment", ID: key})
					clear(f.Image.Trash)
				}
			}
			for _, attempt := range []changes.Command{cmd, restoreVersion(src)} {
				checkRestore(t, f.run(t, f.Request(), attempt), 0, skipped("attachment", key, "referenced"))
			}
			checkRestore(t, f.run(t, f.Request(), restoreGroup(removed.GroupID)), 0, skipped("attachment", key, "conflict"))
			if row := f.row("attachment", key); row.ID != "" && (row.DeletedAt == nil || row.Version != 2) {
				t.Fatal("expired file resurrected")
			}
		})
	}
}
