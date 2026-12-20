package expenses

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func (f *trip) private() changes.Command {
	return add(core.Data{"description": "星原", "split": split("personal"), "tax_refund": refund(f.Actor.MemberID)})
}

func (f *trip) invisible(t *testing.T, actor core.Actor, private changes.Result) {
	t.Helper()
	missing := &core.Error{Code: core.NotFound}
	id := idOf(private)
	f.read(t, actor, func(v *changes.View) {
		for _, target := range []string{id, core.NewID()} {
			d, err := Get(v, target)
			problem(t, err, missing)
			if d != nil {
				t.Fatal("private or missing row had a response body")
			}
		}
		g, err := v.Change(private.GroupID)
		problem(t, err, missing)
		if g != nil {
			t.Fatal("private group had a response body")
		}
		all, err := v.Changes("", 0, "")
		if err != nil {
			t.Fatal(err)
		}
		same(t, all, core.Data{"items": []any{}, "next_cursor": nil})
	})
	for _, version := range []int64{1, 2} {
		f.reject(t, actor, patch(id, version, core.Data{"description": "雾川"}), missing)
		f.reject(t, actor, remove(id, version), missing)
	}
	f.reject(t, actor, changes.Command{Name: "revertChangeSet", Target: private.GroupID}, missing)
}

func TestPersonalExpenseHiddenFromPeerWebAIAndSubsequentClaimants(t *testing.T) {
	f := example()
	item := f.Seed("item", "", core.Data{"title": "星原"})
	cmd := f.private()
	cmd.Input["item_id"] = item.ID
	private := f.run(t, f.ai(f.Actor), cmd)
	id := idOf(private)
	if row := f.row(id); row.PrivateTo != f.Actor.UserID || row.Data["item_id"] != item.ID {
		t.Fatalf("private row lost owner or shared item link: %+v", row)
	}
	same(t, core.Object(private.Body)["split"], split("personal", person(f.Actor.MemberID)))
	same(t, f.get(t, f.Actor, id), private.Body)
	for _, actor := range []core.Actor{f.peer, f.ai(f.peer)} {
		f.invisible(t, actor, private)
		f.read(t, actor, func(v *changes.View) {
			for _, filter := range []core.Data{nil, {"member_id": f.Actor.MemberID}, {"tax_refund": "any"}, {"item_id": item.ID}} {
				rows, err := List(v, filter)
				if err != nil {
					t.Fatal(err)
				}
				same(t, rows, []core.Data{})
			}
		})
	}
	// The original account unclaims its name and joins using another name.
	f.Image.Records[core.Key{Kind: "member", ID: f.Actor.MemberID}].Data["_user_id"] = f.peer.UserID
	f.Image.Records[core.Key{Kind: "member", ID: f.peer.MemberID}].Data["_user_id"] = f.Actor.UserID
	f.invisible(t, f.peer, private)
	same(t, f.get(t, f.Actor, id), private.Body)
}

func TestPersonalTrashRestorationAndDeleteHistoryAreOwnerOnly(t *testing.T) {
	f := example()
	created := f.run(t, f.Actor, f.private())
	id := idOf(created)
	deleted := f.run(t, f.Actor, remove(id, 1))
	if len(f.Delta.AddTrash) != 1 || f.row(id).DeletedAt == nil || f.row(id).Version != 2 {
		t.Fatal("missing expense tombstone")
	}
	entry := f.Delta.AddTrash[0]
	if entry.Key.ID != id || entry.Key.Kind != "expense" || !entry.ExpiresAt.Equal(entry.DeletedAt.AddDate(0, 0, 30)) {
		t.Fatalf("wrong recovery period or key: %+v", entry)
	}
	cmd := changes.Command{Name: "restoreTrashEntry", Target: entry.ID}
	for _, actor := range []core.Actor{f.peer, f.ai(f.peer)} {
		f.read(t, actor, func(v *changes.View) {
			trash, err := v.Trash("", 20)
			if err != nil {
				t.Fatal(err)
			}
			same(t, trash, core.Data{"items": []any{}, "next_cursor": nil})
			_, err = v.Change(deleted.GroupID)
			problem(t, err, &core.Error{Code: core.NotFound})
		})
		f.reject(t, actor, cmd, &core.Error{Code: core.NotFound})
	}
	f.read(t, f.Actor, func(v *changes.View) {
		trash, err := v.Trash("", 20)
		if err != nil {
			t.Fatal(err)
		}
		same(t, trash["items"], []core.Data{{
			"id": entry.ID, "entity": "expense", "entity_id": id, "title": "星原",
			"deleted_at": entry.DeletedAt, "expires_at": entry.ExpiresAt, "deleted_by_member_id": f.Actor.MemberID,
		}})
	})
	restored := f.run(t, f.Actor, cmd)
	want := core.Object(created.Body)
	want["version"], want["updated_at"] = 3, f.row(id).UpdatedAt
	same(t, restored.Body, want)
	if len(f.Image.Trash) != 0 || f.row(id).PrivateTo != f.Actor.UserID {
		t.Fatal("expense restoration changed owner or left a trash entry")
	}
}

func TestPrivateAmountsNeverAffectAnotherViewersRefundHints(t *testing.T) {
	f := example()
	shared := f.run(t, f.Actor, add(core.Data{"tax_refund": refund(f.Actor.MemberID)}))
	id := idOf(shared)
	f.run(t, f.Actor, f.private())
	same(t, hints(f.get(t, f.Actor, id)), []any{leave()})
	for _, actor := range []core.Actor{f.peer, f.ai(f.peer)} {
		same(t, f.get(t, actor, id), shared.Body)
		f.read(t, actor, func(v *changes.View) {
			rows, err := List(v, core.Data{"tax_refund": "any"})
			if err != nil {
				t.Fatal(err)
			}
			same(t, rows, []any{shared.Body})
		})
		f.reject(t, actor, remove(id, 2), &core.Error{Code: core.VersionConflict, Current: shared.Body})
	}
}

func TestPersonalCannotChangeOwnerBookingPassportOrVisibility(t *testing.T) {
	f := example()
	peer := f.peer.MemberID
	booking := f.Seed("booking", "", core.Data{"title": "雾川", "status": "booked"})
	private := f.run(t, f.Actor, f.private())
	id := idOf(private)
	for _, bad := range []core.Data{
		{"payers": []any{paid(peer, 4620)}},
		{"payers": []any{paid(f.Actor.MemberID, 4600), paid(peer, 20)}},
		{"split": split("personal", person(peer))},
		{"split": split("personal", person(f.Actor.MemberID), person(peer))},
		{"tax_refund": refund(peer)},
		{"booking_id": booking.ID},
	} {
		cmd := f.private()
		for key, val := range bad {
			cmd.Input[key] = val
		}
		f.reject(t, f.Actor, cmd, core.Rule("personal_is_mine"))
		f.reject(t, f.Actor, patch(id, 1, bad), core.Rule("personal_is_mine"))
	}
	f.reject(t, f.Actor, patch(id, 1, core.Data{"split": core.Data{"mode": "unknown"}}), core.Invalid("split"))
	f.reject(t, f.Actor, patch(id, 1, core.Data{"split": split("equal")}), core.Rule("expense_visibility_fixed"))
	shared := f.run(t, f.Actor, add(nil))
	f.reject(t, f.Actor, patch(idOf(shared), 1, core.Data{"split": split("personal")}), core.Rule("expense_visibility_fixed"))
}

func TestPrivateHistoricalChargeSurvivesCurrencyChange(t *testing.T) {
	f := example()
	c := f.private()
	c.Input["charged"] = amount(22400, "CNY")
	created := f.run(t, f.Actor, c)
	id := idOf(created)
	f.Image.Records[core.Key{Kind: "book", ID: f.BookID}].Data["settle_currency"] = "USD"
	f.Seed("rate", "", core.Data{"currency": "JPY", "rate": "0.01"})
	edited := f.run(t, f.Actor, patch(id, 1, core.Data{"description": "雾川"}))
	same(t, core.Object(edited.Body)["charged"], amount(22400, "CNY"))
	same(t, core.Object(edited.Body)["effective"], amount(4620, "USD"))
	f.reject(t, f.Actor, patch(id, 2, core.Data{"charged": amount(22401, "CNY")}), core.Invalid("charged"))
	changed := f.run(t, f.Actor, patch(id, 2, core.Data{"charged": amount(5000, "USD")}))
	same(t, core.Object(changed.Body)["effective"], amount(5000, "USD"))
	cleared := f.run(t, f.Actor, patch(id, 3, core.Data{"charged": nil}))
	same(t, core.Object(cleared.Body)["charged"], nil)
	same(t, core.Object(cleared.Body)["effective"], amount(4620, "USD"))
}

func TestOnlyReversalRestoresClearedHistoricalPrivateCharge(t *testing.T) {
	f := example()
	c := f.private()
	old := amount(22400, "CNY")
	c.Input["charged"] = old
	id := idOf(f.run(t, f.Actor, c))
	f.Image.Records[core.Key{Kind: "book", ID: f.BookID}].Data["settle_currency"] = "USD"
	f.Seed("rate", "", core.Data{"currency": "JPY", "rate": "0.01"})
	cleared := f.run(t, f.Actor, patch(id, 1, core.Data{"charged": nil}))
	f.reject(t, f.Actor, patch(id, 2, core.Data{"charged": old}), core.Invalid("charged"))
	f.decide(t, f.Propose(f.row(id), "charged", old), false)
	undo := f.run(t, f.Actor, changes.Command{Name: "revertChangeSet", Target: cleared.GroupID})
	restored := f.get(t, f.Actor, id)
	same(t, restored["charged"], old)
	same(t, restored["effective"], amount(4620, "USD"))
	same(t, restored["version"], 3)
	f.run(t, f.Actor, changes.Command{Name: "revertChangeSet", Target: undo.GroupID})
	same(t, f.get(t, f.Actor, id)["charged"], nil)
}

func TestAccountRebindAllowsPrivateOwnerEditsAndRecoveryOnly(t *testing.T) {
	f := example()
	created := f.run(t, f.Actor, f.private())
	id := idOf(created)
	oldName := f.Actor.MemberID
	f.Image.Records[core.Key{Kind: "member", ID: oldName}].Data["_user_id"] = f.peer.UserID
	f.Image.Records[core.Key{Kind: "member", ID: f.peer.MemberID}].Data["_user_id"] = f.Actor.UserID
	edited := f.run(t, f.Actor, patch(id, 1, core.Data{"description": "雾川"}))
	same(t, core.Object(edited.Body)["payers"], []any{paid(oldName, 4620)})
	same(t, core.Object(edited.Body)["updated_by_member_id"], f.peer.MemberID)
	f.reject(t, f.peer, patch(id, 2, core.Data{"description": "星原"}), &core.Error{Code: core.NotFound})
	f.reject(t, f.Actor, patch(id, 2, core.Data{"tax_refund": refund(f.guest)}), core.Rule("personal_is_mine"))
	f.reject(t, f.Actor, f.private(), core.Rule("personal_is_mine"))
	f.run(t, f.Actor, remove(id, 2))
	restore := changes.Command{Name: "restoreTrashEntry", Target: f.Delta.AddTrash[0].ID}
	f.reject(t, f.peer, restore, &core.Error{Code: core.NotFound})
	restored := f.run(t, f.Actor, restore)
	same(t, core.Object(restored.Body)["split"], split("personal", person(oldName)))
	same(t, core.Object(restored.Body)["tax_refund"], core.Object(created.Body)["tax_refund"])
	same(t, f.row(id).PrivateTo, f.Actor.UserID)
}

func TestHeldCannotGivePersonalRowToAnotherAccount(t *testing.T) {
	f := example()
	created := f.run(t, f.Actor, f.private())
	id := idOf(created)
	group := f.Propose(f.row(id), "description", "雾川")
	f.Image.Groups[group].Pending[0].After.PrivateTo = f.peer.UserID
	f.reject(t, f.Actor, changes.Command{Name: "confirmChangeSet", Target: group}, &core.Error{Code: core.NotFound})
	same(t, f.get(t, f.Actor, id), created.Body)
	same(t, f.row(id).PrivateTo, f.Actor.UserID)
	f.read(t, f.peer, func(v *changes.View) {
		_, err := v.Change(group)
		problem(t, err, &core.Error{Code: core.NotFound})
	})
}
