package changes_test

import (
	"errors"
	"io/fs"
	"slices"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func success(t *testing.T, f *testkit.Fixture, req changes.Request, cmd changes.Command) changes.Result {
	t.Helper()
	res, err := f.Engine.Execute(t.Context(), req, cmd)
	if err != nil {
		domain, _ := errors.AsType[*core.Error](err)
		t.Fatalf("%s: %v (%#v)", cmd.Name, err, domain)
	}
	return res
}

func undo(t *testing.T, f *testkit.Fixture, group string, ids ...string) changes.Result {
	t.Helper()
	cmd := changes.Command{Name: "revertChangeSet", Target: group}
	if len(ids) > 0 {
		cmd.Input = core.Data{"op_ids": ids}
	}
	return success(t, f, f.Request(), cmd)
}

func outcomes(t *testing.T, res changes.Result) []core.Data {
	t.Helper()
	body := core.Object(res.Body)
	if res.GroupID == "" && body["change_set"] != nil || res.GroupID != "" && core.Object(body["change_set"]).String("id") != res.GroupID {
		t.Fatal("group header and result do not agree")
	}
	rows, ok := body["results"].([]core.Data)
	if !ok || len(rows) == 0 {
		t.Fatal("missing outcomes")
	}
	return rows
}

func TestUndoAndRedoPreservePositionsAndAdvanceVersions(t *testing.T) {
	f := testkit.New()
	r, c := moving(f)
	initial := success(t, f, f.Request(), c)
	req := f.Request()
	req.GroupID = initial.GroupID
	latest := int64(2)
	c.Version = &latest
	c.Input = core.Data{"date": "2026-12-03", "sort": "c", "title": "星原"}
	success(t, f, req, c)
	reversed := undo(t, f, initial.GroupID)
	check := func(result changes.Result, previous string, version int64, date, sort string) {
		t.Helper()
		rnow := f.Image.Records[r.Key]
		if rnow.Version != version || rnow.Data.String("date") != date || rnow.Data.String("sort") != sort || rnow.By != f.Actor.MemberID {
			t.Fatalf("image after inverse: %#v", rnow)
		}
		g := f.Image.Groups[previous]
		next := f.Image.Groups[result.GroupID]
		if next == nil || g == nil || next.ID == g.ID || next.Status != "applied" || g.Status != "reverted" || len(next.Ops) != 2 || len(g.Ops) != 2 {
			t.Fatalf("groups after inverse: %#v %#v", g, next)
		}
		rows := outcomes(t, result)
		if len(rows) != 2 {
			t.Fatalf("outcomes: %v", rows)
		}
		for i, op := range g.Ops {
			inverse := next.Ops[1-i]
			if inverse.Action != "move" || inverse.After.Version != version-int64(i) || inverse.Before.Version+1 != inverse.After.Version || f.Image.Reversed[op.ID] != inverse.ID || rows[i]["op_id"] != op.ID || rows[i]["outcome"] != "reverted" || rows[i]["reason"] != nil {
				t.Fatalf("inverse %d: %#v %v", i, inverse, rows)
			}
		}
	}
	check(reversed, initial.GroupID, 5, "2026-12-01", "a")
	redo := undo(t, f, reversed.GroupID)
	check(redo, reversed.GroupID, 7, "2026-12-03", "c")
	_, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "revertChangeSet", Target: initial.GroupID})
	_ = expect(t, err, core.RuleViolation, "not_applied")
}

func TestPartialUndoSkipsChangedByPeerWithoutEmptyGroup(t *testing.T) {
	f := testkit.New()
	first, c := moving(f)
	second := f.Seed("item", "", first.Data)
	third := f.Seed("item", "", first.Data)
	res := success(t, f, f.Request(), c)
	req := f.Request()
	req.GroupID = res.GroupID
	for _, r := range []core.Record{second, third} {
		c.Target = r.ID
		success(t, f, req, c)
	}
	op := f.Image.Groups[res.GroupID].Ops
	actor := core.Actor{UserID: core.NewID(), Via: core.Web}
	peer := f.Seed("member", "", core.Data{"status": "active", "name": "小禾", "_user_id": actor.UserID})
	version := int64(2)
	c.Version = &version
	c.Target = second.ID
	c.Input = core.Data{"sort": "new"}
	success(t, f, changes.Request{Actor: actor, BookID: f.BookID}, c)
	got := undo(t, f, res.GroupID, op[0].ID, op[1].ID)
	rows := outcomes(t, got)
	if len(rows) != 2 || rows[0]["outcome"] != "reverted" || rows[1]["outcome"] != "skipped" || rows[1]["reason"] != "changed_since" || rows[1]["op_id"] != op[1].ID {
		t.Fatal(rows)
	}
	if f.Image.Records[first.Key].Data.String("sort") != "a" || f.Image.Records[second.Key].Data.String("sort") != "new" || f.Image.Records[second.Key].By != peer.ID || f.Image.Records[third.Key].Version != 2 || f.Image.Groups[res.GroupID].Status != "partially_reverted" || len(f.Image.Reversed) != 1 {
		t.Fatal("incorrect partial undo")
	}
	before := len(f.Image.Groups)
	skipped := undo(t, f, res.GroupID, op[1].ID)
	if skipped.GroupID != "" || len(f.Image.Groups) != before || outcomes(t, skipped)[0]["reason"] != "changed_since" {
		t.Fatalf("empty group created: %#v", skipped)
	}
	if n := len(outcomes(t, undo(t, f, res.GroupID))); n != 2 || f.Image.Records[third.Key].Version != 3 {
		t.Fatal("remaining operation not reverted")
	}
	for _, ids := range []any{nil, []string{}, []string{core.NewID()}, []string{op[1].ID, op[1].ID}, []string{op[0].ID}, []int{1}} {
		_, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "revertChangeSet", Target: res.GroupID, Input: core.Data{"op_ids": ids}})
		_ = expect(t, err, core.InvalidRequest, "")
	}
}

func TestUndoCreateAndDeleteUseFreshTrashAndExpiredIDsCannotRestore(t *testing.T) {
	f := testkit.New()
	id := core.NewID()
	key := core.Key{Kind: "item", ID: id}
	f.Engine.Register("add", changes.Policy{}, func(ed *changes.Editor, _ changes.Command) (changes.Result, error) {
		r, err := ed.Create("item", id, core.Data{"title": "雾川"}, "")
		return changes.Result{Body: r.Public()}, err
	})
	created := success(t, f, f.Request(), changes.Command{Name: "add"})
	deletion := undo(t, f, created.GroupID)
	trash := f.Delta.AddTrash[0]
	if f.Image.Records[key].DeletedAt == nil || trash.Version != 2 || len(f.Image.Trash) != 1 || trash.ID == id {
		t.Fatal(trash)
	}
	restored := undo(t, f, deletion.GroupID)
	if f.Image.Records[key].DeletedAt != nil || len(f.Image.Trash) != 0 || !slices.Equal(f.Delta.RemoveTrash, []string{trash.ID}) || f.Image.Records[key].Version != 3 {
		t.Fatal("undo delete lost row or kept stale trash")
	}
	cmd := changes.Command{Name: "restoreTrashEntry", Target: trash.ID}
	_, err := f.Engine.Execute(t.Context(), f.Request(), cmd)
	_ = expect(t, err, core.RuleViolation, "already_exists")
	deletedAgain := undo(t, f, restored.GroupID)
	entry := f.Delta.AddTrash[0]
	if entry.ID == trash.ID || entry.Version != 4 {
		t.Fatal("trash identity reused")
	}
	_, err = f.Engine.Execute(t.Context(), f.Request(), cmd)
	_ = expect(t, err, core.NotFound, "")
	cmd.Target = entry.ID
	withContent := cmd
	withContent.Input = core.Data{"entity_id": id}
	_, err = f.Engine.Execute(t.Context(), f.Request(), withContent)
	if invalid := expect(t, err, core.InvalidRequest, ""); !slices.Equal(invalid.Fields, []string{"body"}) {
		t.Fatalf("unexpected recovery input fields %v", invalid.Fields)
	}
	// A stale index entry must not select the newer valid tombstone, even
	// when both deletion IDs are present in the same snapshot.
	f.Image.Trash[trash.ID] = trash
	_, err = f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: cmd.Name, Target: trash.ID})
	_ = expect(t, err, core.NotFound, "")
	delete(f.Image.Trash, trash.ID)
	modified := entry
	modified.ExpiresAt = time.Now().Add(-time.Hour)
	f.Image.Trash[entry.ID] = modified
	_, err = f.Engine.Execute(t.Context(), f.Request(), cmd)
	_ = expect(t, err, core.NotFound, "")
	if undo(t, f, deletedAgain.GroupID).GroupID != "" {
		t.Fatal("undo resurrected expired tombstone")
	}
	modified = entry
	modified.Version++
	f.Image.Trash[entry.ID] = modified
	_, err = f.Engine.Execute(t.Context(), f.Request(), cmd)
	_ = expect(t, err, core.NotFound, "")
	f.Image.Trash[entry.ID] = entry
	recovered := success(t, f, f.Request(), cmd)
	if value(t, core.Object(recovered.Body)["version"]) != 5 || f.Image.Records[key].DeletedAt != nil || len(f.Image.Trash) > 0 || f.Delta.Ops[0].Before.DeletedAt == nil {
		t.Fatal("restore failed")
	}
}

func TestDayUndoClearsMetadataAndKeepsVersion(t *testing.T) {
	f := testkit.New()
	const date = "2026-12-01"
	f.Engine.Register("day", changes.Policy{}, func(ed *changes.Editor, _ changes.Command) (changes.Result, error) {
		_, err := ed.Create("day", date, core.Data{"title": "星原", "city": "雾川", "photo_id": core.NewID()}, "")
		return changes.Result{}, err
	})
	got := success(t, f, f.Request(), changes.Command{Name: "day"})
	undo(t, f, got.GroupID)
	row := f.Image.Records[core.Key{Kind: "day", ID: date}]
	if row.DeletedAt != nil || row.Version != 2 || len(row.Data) != 3 || row.Data["title"] != nil || row.Data["city"] != nil || row.Data["photo_id"] != nil || len(f.Image.Trash) != 0 {
		t.Fatal(row)
	}
}

func TestUndoGuardsAndTransactionFailure(t *testing.T) {
	f := testkit.New()
	r, c := moving(f)
	res := success(t, f, f.Request(), c)
	cause := core.Rule("date_outside_book")
	f.Engine.Guard("item", func(_ *changes.View, old *core.Record, next core.Record) error {
		if old.Version != 2 || next.Data.String("sort") != "a" {
			t.Fatal("missing historical check")
		}
		return cause
	})
	if undo(t, f, res.GroupID).GroupID != "" {
		t.Fatal("restored invalid item")
	}
	cause = fs.ErrInvalid
	_, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "revertChangeSet", Target: res.GroupID})
	if !errors.Is(err, cause) || f.Image.Records[r.Key].Version != 2 || f.Image.Groups[res.GroupID].Status != "applied" {
		t.Fatal("guard error swallowed")
	}
}

func proposal(f *testkit.Fixture, rs ...core.Record) *state.Group {
	start := time.Now().UTC().Add(-time.Hour)
	g := &state.Group{ID: core.NewID(), BookID: f.BookID, MemberID: f.Actor.MemberID, UserID: f.Actor.UserID, Via: core.MCP, ClientName: "mock", ConnectionID: core.NewID(), Status: "held", CreatedAt: start, UpdatedAt: start}
	for i, r := range rs {
		next := core.Clone(r)
		next.Data["title"] = "星原"
		next.Version = 555
		next.By = core.NewID()
		next.UpdatedAt = start
		next.CreatedAt = start
		op := state.Operation{ID: core.NewID(), Seq: i + 1, GroupID: g.ID, Action: "update", Before: &r, After: next, Fields: []core.Data{{"name": "title", "before": r.Data["title"], "after": "星原"}}}
		g.Pending = append(g.Pending, op)
	}
	f.Image.Groups[g.ID] = g
	return g
}

func TestHeldConfirmationUsesCurrentImagesAndSkipsConflicts(t *testing.T) {
	f := testkit.New()
	first, c := moving(f)
	second := f.Seed("item", "", first.Data)
	g := proposal(f, first, second)
	summary := "雾川"
	g.Summary = &summary
	g.Pending[0].After.PrivateTo = f.Actor.UserID
	c.Input = core.Data{"title": "团团"}
	success(t, f, f.Request(), c)
	cmd := changes.Command{Name: "confirmChangeSet", Target: g.ID}
	got := success(t, f, f.Request(), cmd)
	body := core.Object(got.Body)
	if body["summary"] != nil || f.Image.Groups[g.ID].Summary != nil {
		t.Fatal("summary of skipped private proposal retained")
	}
	if got.GroupID != g.ID || body.String("status") != "applied" || value(t, body["op_count"]) != 1 {
		t.Fatalf("group = %+v", got)
	}
	skip, ok := body["skipped"].([]core.Data)
	if !ok || len(skip) != 1 || skip[0]["op_id"] != g.Pending[0].ID || skip[0]["reason"] != "changed_since" || skip[0]["outcome"] != "skipped" {
		t.Fatal(body)
	}
	if f.Image.Records[first.Key].Data.String("title") != "团团" || f.Image.Records[second.Key].Data.String("title") != "星原" || len(f.Delta.Ops) != 1 || len(f.Delta.Groups) != 1 || len(f.Image.Groups[g.ID].Pending) != 0 {
		t.Fatal("applied wrong proposals")
	}
	op := f.Delta.Ops[0]
	if op.Seq != 1 || op.Before.Version != 1 || op.After.Version != 2 || op.ID != g.Pending[1].ID || !op.After.CreatedAt.Equal(second.CreatedAt) || op.After.By != f.Actor.MemberID || !op.After.UpdatedAt.Equal(f.Last.Now) {
		t.Fatalf("used stale proposed metadata: %#v", op)
	}
	_, err := f.Engine.Execute(t.Context(), f.Request(), cmd)
	_ = expect(t, err, core.RuleViolation, "not_held")
	undo(t, f, g.ID)
	if f.Image.Records[second.Key].Data.String("title") != "雾川" {
		t.Fatal("confirmed group not reversible")
	}
}

func TestHeldOnlyWebOwnerCanDecideOnce(t *testing.T) {
	for _, name := range []string{"confirmChangeSet", "discardChangeSet"} {
		t.Run(name, func(t *testing.T) {
			f := testkit.New()
			r, c := moving(f)
			g := proposal(f, r)
			cmd := changes.Command{Name: name, Target: g.ID}
			ai := f.Request()
			ai.Actor.Via = core.MCP
			ai.Actor.AIConnectionID = g.ConnectionID
			ai.Actor.Connection = &core.Connection{BookIDs: []string{f.BookID}, Write: true}
			_, err := f.Engine.Execute(t.Context(), ai, cmd)
			_ = expect(t, err, core.HumanOnly, "")
			peer := f.Request()
			peer.Actor.UserID = core.NewID()
			f.Seed("member", "", core.Data{"status": "active", "_user_id": peer.Actor.UserID})
			_, err = f.Engine.Execute(t.Context(), peer, cmd)
			_ = expect(t, err, core.Forbidden, "")
			if name == "confirmChangeSet" {
				success(t, f, f.Request(), c)
			}
			before := f.Image.Records[r.Key].Version
			res := success(t, f, f.Request(), cmd)
			if res.GroupID != g.ID || core.Object(res.Body).String("status") != "discarded" || len(f.Delta.Ops) != 0 || len(f.Delta.Groups) != 1 || f.Image.Records[r.Key].Version != before {
				t.Fatalf("discard or all stale: %#v", res)
			}
			if _, ok := core.Object(res.Body)["skipped"]; ok != (name == "confirmChangeSet") {
				t.Fatal("incorrect skip reporting")
			}
			_, err = f.Engine.Execute(t.Context(), f.Request(), cmd)
			_ = expect(t, err, core.RuleViolation, "not_held")
		})
	}
}

func TestMemberReferencesIncludePrivateAndDeletedRows(t *testing.T) {
	f := testkit.New()
	name := f.Seed("member", "", core.Data{"order": 3})
	now := time.Now()
	name.DeletedAt = &now
	f.Image.Records[name.Key] = name
	check := func(want bool) {
		t.Helper()
		err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
			if v.NextMemberOrder() != 4 || v.MemberReferenced(name.ID) != want {
				t.Fatalf("order %d ref %v", v.NextMemberOrder(), v.MemberReferenced(name.ID))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, field := range []core.Data{{"participant_ids": []string{name.ID}}, {"assignee_member_id": name.ID}, {"payers": []core.Data{{"member_id": name.ID}}}} {
		r := f.Seed("item", "", field)
		r.PrivateTo = core.NewID()
		r.DeletedAt = &now
		f.Image.Records[r.Key] = r
		check(true)
		r.BookID = core.NewID()
		f.Image.Records[r.Key] = r
		check(false)
	}
	f.Seed("item", "", core.Data{"title": name.ID})
	check(false)
}
