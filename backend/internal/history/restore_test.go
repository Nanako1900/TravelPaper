package history_test

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestFieldRestoreFirstChecksVersionThenPreservesOtherChanges(t *testing.T) {
	f := setup()
	f.run(t, f.Request(), changes.Command{Name: "patchDay", Target: first, Version: number(0), Input: core.Data{"city": "雾川", "title": "示例之旅"}})
	source := f.save(t)
	f.run(t, f.peer, changes.Command{Name: "patchDay", Target: first, Version: number(1), Input: core.Data{"city": "星原", "title": "团团"}})
	cmd := single(source, "day", first, 1)
	cmd.Input["field"] = "city"
	p := f.reject(t, f.Request(), cmd, core.VersionConflict, "")
	same(t, p, core.Data{"entity": "day", "date": first, "entity_id": nil, "version": 2, "updated_by_member_id": f.peer.Actor.MemberID,
		"fields": []core.Data{{"name": "city", "before": nil, "after": "星原"}, {"name": "title", "before": nil, "after": "团团"}}})
	cmd.Version = number(2)
	r := f.run(t, f.ai, cmd)
	checkRestore(t, r, 1)
	day := f.row("day", first)
	if day.Version != 3 || day.Data.String("city") != "雾川" || day.Data.String("title") != "团团" || f.Image.Groups[r.GroupID].Via != core.MCP {
		t.Fatalf("wrong day after partial restore %v", day)
	}
	cmd.Version = number(3)
	checkRestore(t, f.run(t, f.Request(), cmd), 0)
	if f.row("day", first).Version != 3 {
		t.Fatal("no-op advanced version")
	}
	f.run(t, f.peer, changes.Command{Name: "revertChangeSet", Target: r.GroupID})
	day = f.row("day", first)
	if day.Version != 4 || day.Data.String("city") != "星原" || day.Data.String("title") != "团团" {
		t.Fatal("failed to undo field restoration")
	}
}

func TestRestoreRemovedEntryNeedsZeroVersionAndKeepsLineage(t *testing.T) {
	f := setup()
	key := f.item(t, first, "雾川")
	source := f.save(t)
	f.run(t, f.peer, changes.Command{Name: "deleteItem", Target: key, Version: number(1)})
	cmd := single(source, "item", key, 1)
	p := f.reject(t, f.Request(), cmd, core.VersionConflict, "")
	same(t, p, core.Data{"entity": "item", "entity_id": key, "date": nil, "version": 0, "updated_by_member_id": nil, "fields": []core.Data{}})
	cmd.Version = number(0)
	cmd.Input["field"] = "title"
	f.reject(t, f.Request(), cmd, core.InvalidRequest, "field")
	delete(cmd.Input, "field")
	checkRestore(t, f.run(t, f.Request(), cmd), 1)
	row := f.row("item", key)
	if row.DeletedAt != nil || row.Version != 3 || len(f.Image.Trash) != 0 || row.Data.String("_restored_from") == "" {
		t.Fatalf("wrong restored tombstone %v", row)
	}
	same(t, f.diff(t, f.Actor, source, "", false)["sections"], []core.Data{})
	f.run(t, f.Request(), changes.Command{Name: "deleteItem", Target: key, Version: number(3)})
	delete(f.Image.Records, row.Key)
	clear(f.Image.Trash)
	checkRestore(t, f.run(t, f.Request(), cmd), 1)
	if f.row("item", key).Version != 5 || f.Delta.Recreate[row.Key] != 5 {
		t.Fatal("manual snapshot outliving trash reused an old version")
	}
}

func TestRestoreDifferenceRejectsAmbiguousOrUntrustedInputs(t *testing.T) {
	f := setup()
	item := f.item(t, first, "雾川")
	src := f.save(t)
	valid := single(src, "item", item, 1)
	for _, bad := range []struct {
		key   string
		value any
		field string
	}{
		{"entity", "member", "entity"}, {"entity", "book", "entity"}, {"entity", "snapshot", "entity"},
		{"entity_id", first, "entity_id"}, {"date", first, "entity_id"}, {"change_set_id", core.NewID(), "change_set_id"},
		{"from", "now", "from"}, {"field", "_restored_from", "field"}, {"field", "", "field"}, {"field", nil, "field"},
		{"field", "booking_id", "field"}, {"field", "time.kind", "field"}, {"field", "currency", "field"},
	} {
		cmd := valid
		cmd.Input = core.Clone(valid.Input)
		cmd.Input[bad.key] = bad.value
		f.reject(t, f.Request(), cmd, core.InvalidRequest, bad.field)
	}
	for _, v := range []*int64{nil, number(-1), number(1000000000000000)} {
		cmd := valid
		cmd.Version = v
		f.reject(t, f.Request(), cmd, core.InvalidRequest, "If-Match")
	}
	f.reject(t, f.Request(), single(src, "day", "2026-02-29", 0), core.InvalidRequest, "date")
	f.reject(t, f.Request(), single(src, "item", core.NewID(), 0), core.NotFound, "")
	f.reject(t, f.Request(), single(core.NewID(), "item", item, 1), core.NotFound, "")
	f.reject(t, f.Request(), changes.Command{Name: "restoreDifference", Input: core.Data{"change_set_id": core.NewID()}, Version: number(0)}, core.InvalidRequest, "If-Match")
	checkRestore(t, f.run(t, f.Request(), valid), 0)
}

func TestGroupRestoreRechecksVersionsAndUndoRestoresOnlyAffectedRows(t *testing.T) {
	f := setup()
	one := f.run(t, f.ai, changes.Command{Name: "createItem", Input: core.Data{"date": first, "title": "雾川"}})
	two := f.run(t, f.ai, changes.Command{Name: "patchDay", Target: first, Version: number(0), Input: core.Data{"city": "星原"}})
	if one.GroupID != two.GroupID {
		t.Fatal("test setup did not create one group")
	}
	f.run(t, f.peer, changes.Command{Name: "patchItem", Target: id(one), Version: number(1), Input: core.Data{"title": "团团"}})
	cmd := changes.Command{Name: "restoreDifference", Input: core.Data{"change_set_id": one.GroupID}}
	r := f.run(t, f.peer, cmd)
	checkRestore(t, r, 1, skipped("item", id(one), "conflict"))
	if f.row("day", first).Data["city"] != nil || f.row("item", id(one)).Data.String("title") != "团团" ||
		f.Image.Groups[one.GroupID].Status != "partially_reverted" {
		t.Fatal("partial restore changed an intervening edit")
	}
	checkRestore(t, f.run(t, f.Request(), cmd), 0, skipped("item", id(one), "conflict"))
	f.run(t, f.Request(), changes.Command{Name: "revertChangeSet", Target: r.GroupID})
	if f.row("day", first).Data.String("city") != "星原" || f.row("item", id(one)).Version != 2 {
		t.Fatal("undo failed or changed skipped item")
	}
	cmd.Input["change_set_id"] = r.GroupID
	f.reject(t, f.Request(), cmd, core.RuleViolation, "not_applied")
	cmd.Input["change_set_id"] = core.NewID()
	f.reject(t, f.Request(), cmd, core.NotFound, "")
}

func TestAIGroupRestoreWaitsForConfirmationAndRechecksChanges(t *testing.T) {
	f := setup()
	firstEdit := f.run(t, f.Request(), changes.Command{Name: "patchDay", Target: first, Version: number(0), Input: core.Data{"city": "雾川"}})
	f.ai.Actor.Connection.HoldChanges = true
	cmd := changes.Command{Name: "restoreDifference", Input: core.Data{"change_set_id": firstEdit.GroupID}}
	held := f.run(t, f.ai, cmd)
	if held.Status != 202 || f.row("day", first).Data.String("city") != "雾川" || f.Image.Groups[firstEdit.GroupID].Status != "applied" {
		t.Fatal("held inverse leaked into live content")
	}
	f.run(t, f.peer, changes.Command{Name: "patchDay", Target: first, Version: number(1), Input: core.Data{"city": "星原"}})
	confirmed := f.run(t, f.Request(), changes.Command{Name: "confirmChangeSet", Target: held.GroupID})
	if len(array(t, core.Object(confirmed.Body), "skipped")) != 1 || f.row("day", first).Data.String("city") != "星原" ||
		f.Image.Groups[firstEdit.GroupID].Status != "applied" {
		t.Fatal("stale held inverse succeeded")
	}
}

func TestRestoringOneFieldToAnUneditedDayClearsOnlyThatField(t *testing.T) {
	f := setup()
	source := f.save(t)
	f.run(t, f.peer, changes.Command{Name: "patchDay", Target: first, Version: number(0), Input: core.Data{"city": "雾川", "title": "星原"}})
	cmd := single(source, "day", first, 1)
	cmd.Input["field"] = "city"
	result := f.run(t, f.Request(), cmd)
	checkRestore(t, result, 1)
	day := f.row("day", first)
	if day.Version != 2 || day.Data["city"] != nil || day.Data["title"] != "星原" {
		t.Fatal("reset more than the requested sparse field")
	}
	same(t, entry(t, f.diff(t, f.Actor, source, "", false), first, "")["fields"], []core.Data{{"name": "title", "before": nil, "after": "星原"}})
	cmd.Version = number(2)
	checkRestore(t, f.run(t, f.Request(), cmd), 0)
}

func TestRestoreAfterConcurrentDeletionOfNewItemReportsMissingCurrent(t *testing.T) {
	f := setup()
	source := f.save(t)
	target := f.item(t, first, "雾川")
	f.run(t, f.peer, changes.Command{Name: "deleteItem", Target: target, Version: number(1)})
	cmd := single(source, "item", target, 1)
	current := f.reject(t, f.Request(), cmd, core.VersionConflict, "")
	same(t, current, core.Data{"entity": "item", "entity_id": target, "date": nil, "version": 0, "updated_by_member_id": nil, "fields": []core.Data{}})
	cmd.Version = number(0)
	checkRestore(t, f.run(t, f.Request(), cmd), 0)
}
