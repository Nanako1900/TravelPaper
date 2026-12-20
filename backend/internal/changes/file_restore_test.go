package changes_test

import (
	"maps"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func selectionCommands(f *testkit.Fixture) {
	f.Engine.Register("selectPhoto", changes.Policy{Snapshots: true}, func(ed *changes.Editor, c changes.Command) (changes.Result, error) {
		key := core.Key{Kind: c.Input.String("kind"), ID: c.Input.String("id")}
		var changed bool
		var err error
		switch c.Input.String("do") {
		case "clear":
			changed, err = ed.ClearPrimary(key)
		case "without":
			changed, err = ed.RestoreWithoutPhoto(c.Target, key)
		default:
			changed, err = ed.RestoreRecord(c.Target, key, c.Input.String("do"))
		}
		return changes.Result{Body: core.Data{"changed": changed}}, err
	})
}

func TestRestoreParentBeforeSelectingSnapshotPhotoAndUndoInReverse(t *testing.T) {
	for _, kind := range []string{"day", "item", "book"} {
		f, _ := fileFixture()
		selectionCommands(f)
		field, key := "cover_photo_id", core.Key{Kind: kind, ID: core.NewID()}
		switch kind {
		case "day":
			field, key.ID = "photo_id", "2026-12-03"
		case "book":
			key.ID = f.BookID
		}
		selected := core.NewID()
		parent := f.Seed(kind, key.ID, core.Data{field: selected, "title": "雾川", "archived": false})
		guard := func(_ *changes.View, _ *core.Record, after core.Record) error {
			if after.Data[field] != nil && after.Data[field] != selected {
				return &core.Error{Code: core.Forbidden}
			}
			return nil
		}
		f.Engine.Guard("attachment", guard)
		f.Engine.Guard(kind, guard)
		save := success(t, f, f.Request(), changes.Command{Name: "createSnapshot", Input: core.Data{"name": "星原"}})
		cmd := changes.Command{Name: "selectPhoto", Target: core.Object(save.Body).String("id"), Input: core.Data{"kind": kind, "id": parent.ID, "do": "clear"}}
		current := core.Clone(f.Image.Records[key])
		later := core.NewID()
		current.Data[field], current.Data["title"] = later, "星原"
		f.Image.Records[key] = current
		cleared := success(t, f, f.Request(), cmd)
		if !core.Object(cleared.Body).Bool("changed") || f.Image.Records[key].Data[field] != nil || f.Image.Records[key].Version != 2 || f.Image.Groups[cleared.GroupID].Ops[0].Before.Data[field] != later {
			t.Fatal(kind, "selection did not clear as a guarded edit")
		}
		if noop := success(t, f, f.Request(), cmd); noop.GroupID != "" || core.Object(noop.Body).Bool("changed") {
			t.Fatal("wrote an empty selection")
		}
		req := f.Request()
		req.GroupID = cleared.GroupID
		wantTitle := "星原"
		version := int64(3)
		if kind != "book" {
			cmd.Input["do"] = "without"
			result := success(t, f, req, cmd)
			if !core.Object(result.Body).Bool("changed") || f.Image.Records[key].Data[field] != nil || f.Image.Records[key].Data["title"] != "雾川" {
				t.Fatal(kind, "parent did not restore independently")
			}
			wantTitle = "雾川"
			version++
		} else {
			for _, action := range []string{"title", "", "without"} {
				cmd.Input["do"] = action
				_, err := f.Engine.Execute(t.Context(), req, cmd)
				code := core.InvalidRequest
				if action == "without" {
					code = core.Forbidden
				}
				_ = expect(t, err, code, "")
			}
		}
		cmd.Input["do"] = field
		success(t, f, req, cmd)
		after := f.Image.Records[key]
		if after.Data[field] != selected || after.Data["title"] != wantTitle || after.Version != version || f.Image.Snapshots[cmd.Target].Records[key].Data[field] != selected {
			t.Fatal(kind, "wrong selection or snapshot modified")
		}
		// The recorded before image is checked even on undo. The newer, unknown
		// selection is still refused by the resource guard on the last step.
		res := undo(t, f, cleared.GroupID)
		if outcomes(t, res)[0]["outcome"] != "skipped" || f.Image.Records[key].Data[field] != nil || f.Image.Records[key].Data["title"] != "星原" {
			t.Fatal(kind, "undo bypassed guard or order")
		}
	}
}

func TestDeferredPhotoKeepsOnlyLiveSelectionWhileRestoringOtherFields(t *testing.T) {
	for _, live := range []bool{true, false} {
		f, _ := fileFixture()
		selectionCommands(f)
		check := func(*changes.View, *core.Record, core.Record) error { return nil }
		f.Engine.Guard("attachment", check)
		f.Engine.Guard("item", check)
		parent := f.Seed("item", "", core.Data{"cover_photo_id": core.NewID(), "title": "雾川"})
		save := success(t, f, f.Request(), changes.Command{Name: "createSnapshot", Input: core.Data{"name": "星原"}})
		current := core.Clone(f.Image.Records[parent.Key])
		current.Data["cover_photo_id"] = core.NewID()
		current.Data["title"] = "星原"
		var selected any
		if live {
			selected = current.Data["cover_photo_id"]
		} else {
			current.DeletedAt = &current.UpdatedAt
		}
		f.Image.Records[parent.Key] = current
		cmd := changes.Command{Name: "selectPhoto", Target: core.Object(save.Body).String("id"), Input: core.Data{"kind": "item", "id": parent.ID, "do": "without"}}
		result := success(t, f, f.Request(), cmd)
		got := f.Image.Records[parent.Key]
		if !core.Object(result.Body).Bool("changed") || got.Data["title"] != "雾川" || got.DeletedAt != nil || got.Data["cover_photo_id"] != selected {
			t.Fatalf("live=%v, got %+v", live, got)
		}
	}
}

func TestPhotoReplayRequiresParentAndFileGuardsAndNeverEditsOtherKinds(t *testing.T) {
	for _, mode := range []string{"no file guard", "no parent guard", "unsupported", "missing", "denied", "foreign book"} {
		f, _ := fileFixture()
		selectionCommands(f)
		kind := "item"
		if mode == "unsupported" {
			kind = "expense"
		}
		if mode == "foreign book" {
			kind = "book"
		}
		p := f.Seed(kind, "", core.Data{"cover_photo_id": core.NewID()})
		check := func(*changes.View, *core.Record, core.Record) error {
			if mode == "denied" {
				return &core.Error{Code: core.Forbidden}
			}
			return nil
		}
		if mode != "no file guard" {
			f.Engine.Guard("attachment", check)
		}
		if mode != "no parent guard" {
			f.Engine.Guard(kind, check)
		}
		if mode == "missing" {
			delete(f.Image.Records, p.Key)
		}
		want := core.Forbidden
		if mode == "missing" || mode == "foreign book" {
			want = core.NotFound
		}
		cmd := changes.Command{Name: "selectPhoto", Input: core.Data{"kind": kind, "id": p.ID, "do": "clear"}}
		_, err := f.Engine.Execute(t.Context(), f.Request(), cmd)
		_ = expect(t, err, want, "")
		if mode == "unsupported" || mode == "no file guard" || mode == "no parent guard" {
			cmd.Input["do"] = "without"
			_, err = f.Engine.Execute(t.Context(), f.Request(), cmd)
			_ = expect(t, err, core.Forbidden, "")
		}
		if len(f.Image.Groups) > 0 {
			t.Fatal("unexpected write")
		}
	}
}

func TestVisibleLedgerOperationsConsiderBothSidesAndExcludePrivateReversals(t *testing.T) {
	f, _ := fileFixture()
	makeFile := func(role, owner string) core.Record {
		r := f.Seed("attachment", "", core.Data{"role": role})
		r.PrivateTo = owner
		f.Image.Records[r.Key] = r
		return r
	}
	shared := makeFile("receipt", "")
	inbox := makeFile("inbox", f.Actor.UserID)
	personal := makeFile("receipt", f.Actor.UserID)
	voucher := makeFile("voucher", "")
	photo := makeFile("photo", "")
	hidden := makeFile("inbox", core.NewID())
	expense := f.Seed("expense", "", core.Data{})
	g := proposal(f, shared, inbox, personal, voucher, photo, hidden, expense, shared)
	g.Ops, g.Pending = g.Pending, nil
	g.Ops[0].Before = nil
	for _, i := range []int{1, 5} {
		b := core.Clone(g.Ops[i].After)
		b.PrivateTo = ""
		b.Data["role"] = "receipt"
		g.Ops[i].Before = &b
	}
	f.Image.Reversed[g.Ops[7].ID] = core.NewID()
	want := map[string]bool{g.Ops[0].ID: true, g.Ops[1].ID: true, g.Ops[6].ID: true}
	verify := func(expected map[string]bool) {
		t.Helper()
		if err := f.Engine.ReadHistory(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
			if got := v.LedgerChanges(g.ID); !maps.Equal(got, expected) || len(v.LedgerChanges(core.NewID())) != 0 {
				t.Fatalf("group %s: got %v, want %v", g.Status, got, expected)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, status := range []string{"applied", "partially_reverted"} {
		g.Status = status
		verify(want)
	}
	for _, status := range []string{"held", "discarded", "reverted"} {
		g.Status = status
		verify(nil)
	}
	g.Status = "applied"
	g.BookID = core.NewID()
	verify(nil)
}

func TestOnlySharedReceiptsTriggerSettledBookApproval(t *testing.T) {
	for _, kind := range []string{"personal", "expense", "item", "booking"} {
		f, ai := fileFixture()
		f.Engine.CheckSettlement(func(*changes.View) (bool, error) { return true, nil })
		typ := kind
		if kind == "personal" {
			typ = "expense"
		}
		dst := f.Seed(typ, "", core.Data{})
		if kind == "personal" {
			dst.PrivateTo = f.Actor.UserID
			f.Image.Records[dst.Key] = dst
		}
		r := addFile(t, f, newFile())
		cmd := changes.Command{Name: "fileInbox", Target: r.ID, Version: &r.Version, Input: core.Data{"type": typ, "id": dst.ID}}
		filed := success(t, f, ai, cmd)
		if kind == "expense" {
			id := heldResult(t, filed)
			if f.Image.Records[r.Key].PrivateTo != f.Actor.UserID || len(f.Image.Groups[id].Pending) != 1 {
				t.Fatal("receipt published before approval")
			}
		} else if filed.Status != 200 || f.Image.Records[r.Key].Version != 2 {
			t.Fatalf("%s unexpectedly pending", kind)
		}
	}
}
