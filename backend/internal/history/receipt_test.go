package history_test

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/history"
)

func (f *trip) settle(t *testing.T) {
	t.Helper()
	sent := f.run(t, f.peer, changes.Command{Name: "markTransferSent", Input: core.Data{
		"from_member_id": f.peer.Actor.MemberID, "to_member_id": f.Actor.MemberID, "amount": money(100, "CNY"),
	}})
	f.run(t, f.Request(), changes.Command{Name: "confirmTransfer", Target: id(sent), Version: number(1)})
	f.read(t, f.Actor, func(v *changes.View) {
		if settled, err := v.Settled(); !settled || err != nil {
			t.Fatalf("expected settled book: %v", err)
		}
	})
}

func TestGroupUnfilesBeforeRemovingExpenseAndReversesOnlyVisibleOperations(t *testing.T) {
	f := fileTrip()
	key := id(f.run(t, f.Request(), upload(nil, false)))
	src := f.save(t)
	cost := f.run(t, f.ai, purchase(200, "CNY"))
	filed := f.run(t, f.ai, fileInbox(key, 1, target("expense", id(cost))))
	if filed.GroupID != cost.GroupID {
		t.Fatal("filing was not in the expense group")
	}
	cmd := restoreGroup(cost.GroupID)
	// The peer sees the expense but cannot undo a transition to another
	// user's inbox. The shared receipt prevents deleting its parent.
	checkRestore(t, f.run(t, f.peer, cmd), 0, skipped("expense", id(cost), "conflict"))
	if f.row("expense", id(cost)).DeletedAt != nil || f.row("attachment", key).PrivateTo != "" {
		t.Fatal("peer changed the filing")
	}
	restored := f.run(t, f.Request(), cmd)
	checkRestore(t, restored, 2)
	ops := f.Image.Groups[restored.GroupID].Ops
	if len(ops) != 2 || ops[0].After.ID != key || ops[1].After.ID != id(cost) || f.row("expense", id(cost)).DeletedAt == nil {
		t.Fatal("expense removed before its receipt was unfiled")
	}
	f.assertInbox(t, key, 3)
	same(t, f.diff(t, f.Actor, src, "", false)["sections"], []core.Data{})
	checkRestore(t, f.run(t, f.Request(), restoreGroup(restored.GroupID)), 2)
	row := f.row("attachment", key)
	if row.PrivateTo != "" || row.Data["role"] != "receipt" || f.row("expense", id(cost)).DeletedAt != nil {
		t.Fatal("redo lost the shared filing")
	}
	same(t, row.Data["target"], target("expense", id(cost)))
}

func TestPrivateReceiptsAndInboxLeaveNoTraceForPeersOrTheirAI(t *testing.T) {
	f := fileTrip()
	personalCost := id(f.run(t, f.Request(), personal(100)))
	src := id(f.run(t, f.Request(), changes.Command{Name: "setFinalSnapshot", Target: f.save(t)}))
	receipt := f.run(t, f.ai, upload(target("expense", personalCost), false))
	inbox := f.run(t, f.ai, upload(nil, false))
	if receipt.GroupID != inbox.GroupID {
		t.Fatal("expected one private group")
	}
	pre := f.Image.Groups[receipt.GroupID].PreSnapshotID
	ai := f.peer
	ai.Actor.Via, ai.Actor.AIConnectionID, ai.Actor.Connection = core.MCP, core.NewID(), f.ai.Actor.Connection
	for _, req := range []changes.Request{f.peer, ai} {
		report := f.diff(t, req.Actor, src, "now", false)
		if core.Object(report["summary"])["total"] != 0 {
			t.Fatal("private uploads affected visible totals")
		}
		same(t, report["sections"], []core.Data{})
		f.read(t, req.Actor, func(v *changes.View) {
			base := history.Baseline(v)
			if base["changes_since"] != 0 || len(array(t, base, "highlights")) != 0 {
				t.Fatal("private uploads affected highlights")
			}
			page, err := history.List(v, "", 1)
			if err != nil || array(t, page, "items")[0]["id"] != src || array(t, page, "items")[0]["diff_to_now"] != 0 {
				t.Fatal("private group changed snapshot page")
			}
			hidden, err := history.Compare(v, pre, "", false)
			expectMissing(t, hidden, err)
		})
		for _, key := range []string{id(receipt), id(inbox)} {
			if f.reject(t, req, single(src, "attachment", key, 0), core.NotFound, "") != nil {
				t.Fatal("stale conflict revealed private file")
			}
		}
		f.reject(t, req, restoreGroup(receipt.GroupID), core.NotFound, "")
	}
	checkRestore(t, f.run(t, f.peer, restoreVersion(src, "ledger", "itinerary", "bookings", "pages")), 0)
	if f.row("attachment", id(receipt)).DeletedAt != nil || f.row("attachment", id(inbox)).DeletedAt != nil {
		t.Fatal("another member removed private files")
	}
}

func TestSettledSharedReceiptProtectedWhileOwnerRestoresPrivateReceipt(t *testing.T) {
	for _, mode := range []string{"single", "group", "snapshot"} {
		t.Run(mode, func(t *testing.T) {
			f := fileTrip()
			cost := id(f.run(t, f.Request(), purchase(200, "CNY")))
			mine := id(f.run(t, f.Request(), personal(100)))
			key := id(f.run(t, f.Request(), upload(nil, false)))
			f.settle(t)
			src := f.save(t)
			public := f.run(t, f.Request(), fileInbox(key, 1, target("expense", cost)))
			req := f.Request()
			req.GroupID = public.GroupID
			private := id(f.run(t, req, upload(target("expense", mine), false)))
			skip := skipped("attachment", key, "settled")
			switch mode {
			case "single":
				checkRestore(t, f.run(t, f.Request(), single(src, "attachment", key, 2)), 0, skip)
				checkRestore(t, f.run(t, f.Request(), single(src, "attachment", private, 1)), 1)
			case "group":
				checkRestore(t, f.run(t, f.Request(), restoreGroup(public.GroupID)), 1, skip)
			case "snapshot":
				checkRestore(t, f.run(t, f.Request(), restoreVersion(src, "ledger")), 1, skip)
			}
			row := f.row("attachment", key)
			if row.Data.String("role") != "receipt" || row.DeletedAt != nil || row.PrivateTo != "" || row.Version != 2 || f.row("attachment", private).DeletedAt == nil {
				t.Fatal("wrong settlement exception")
			}
		})
	}
}

func TestSettledBookCannotPublishOldReceiptFromInbox(t *testing.T) {
	f := fileTrip()
	cost := id(f.run(t, f.Request(), purchase(200, "CNY")))
	key := id(f.run(t, f.Request(), upload(nil, false)))
	inbox := f.save(t)
	f.run(t, f.Request(), fileInbox(key, 1, target("expense", cost)))
	shared := f.save(t)
	inverse := f.run(t, f.Request(), single(inbox, "attachment", key, 2))
	f.settle(t)
	for _, cmd := range []changes.Command{single(shared, "attachment", key, 3), restoreGroup(inverse.GroupID)} {
		checkRestore(t, f.run(t, f.Request(), cmd), 0, skipped("attachment", key, "settled"))
		f.assertInbox(t, key, 3)
	}
}

func TestHeldReceiptRestoreRechecksSettlementAtConfirmation(t *testing.T) {
	f := fileTrip()
	cost := id(f.run(t, f.Request(), purchase(200, "CNY")))
	key := id(f.run(t, f.Request(), upload(nil, false)))
	src := f.save(t)
	f.run(t, f.Request(), fileInbox(key, 1, target("expense", cost)))
	f.ai.Actor.Connection.HoldChanges = true
	held := f.run(t, f.ai, single(src, "attachment", key, 2))
	if held.Status != 202 || f.row("attachment", key).Version != 2 {
		t.Fatal("held restore applied before confirmation")
	}
	op := f.Image.Groups[held.GroupID].Pending[0].ID
	f.settle(t)
	result := f.run(t, f.Request(), changes.Command{Name: "confirmChangeSet", Target: held.GroupID})
	same(t, core.Object(result.Body)["skipped"], []core.Data{{"op_id": op, "outcome": "skipped", "reason": "settled"}})
	if f.row("attachment", key).PrivateTo != "" || f.row("attachment", key).Version != 2 || f.Image.Groups[held.GroupID].Status != "discarded" {
		t.Fatal("held receipt bypassed settlement")
	}
}
