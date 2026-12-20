package changes_test

import (
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func saveVersion(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	s, err := ed.SaveSnapshot(c.Input.String("name"), c.Target, false)
	return changes.Result{Status: 201, Body: core.Data{"id": s.ID}}, err
}

func TestPurgedPrivateRevisionNeverUsesAnOlderPublicAttribution(t *testing.T) {
	f, ai := aiFixture()
	item, move := moving(f)
	first := success(t, f, ai, move)
	current := f.Image.Records[item.Key]
	last := success(t, f, f.Request(), changes.Command{Name: "erase", Target: item.ID, Version: &current.Version})
	op := &f.Image.Groups[last.GroupID].Ops[0]
	op.Before.PrivateTo = core.NewID()
	op.After.PrivateTo = op.Before.PrivateTo
	delete(f.Image.Records, item.Key)
	err := f.Engine.ReadSnapshots(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		if src, ok := v.Origin(item.Key, 0); ok || src.GroupID != "" {
			t.Fatal("purged private operation was attributed to another group")
		}
		if src, ok := v.Origin(item.Key, current.Version); !ok || src.GroupID != first.GroupID {
			t.Fatal("the explicitly requested public version lost attribution")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
func fixtureVersions(f *testkit.Fixture) {
	f.Engine.Register("createSnapshot", changes.Policy{Snapshots: true, NoAppend: true}, saveVersion)
	f.Engine.Register("setFinalSnapshot", changes.Policy{Snapshots: true, NoAppend: true, HumanOnly: true}, saveVersion)
	f.Engine.Register("restoreSnapshot", changes.Policy{Snapshots: true, HumanOnly: true}, func(ed *changes.Editor, c changes.Command) (changes.Result, error) {
		ok, err := ed.RestoreRecord(c.Target, core.Key{Kind: "item", ID: c.Input.String("id")}, c.Input.String("field"))
		return changes.Result{Body: core.Data{"ok": ok}}, err
	})
}
func TestDailyBeforeImageFollowsDestinationDateAndAIReplacesSameInstantDaily(t *testing.T) {
	f, req := aiFixture()
	f.Seed("book", f.BookID, core.Data{"timezone": "Asia/Tokyo"})
	f.Seed("invite", "", core.Data{"_digest": core.NewID()})
	f.Now = time.Date(2026, 12, 1, 14, 59, 0, 0, time.UTC)
	cmd := addItems(4)
	success(t, f, f.Request(), cmd[0])
	success(t, f, f.Request(), cmd[1])
	if len(f.Image.Snapshots) != 1 {
		t.Fatal("duplicate daily")
	}
	for _, s := range f.Image.Snapshots {
		if len(s.Records) != 2 || s.Day != "2026-12-01" || s.GroupID != "" || s.Kind != "auto_daily" || s.Name != nil {
			t.Fatal("wrong first image or saved an invitation")
		}
	}
	f.Now = f.Now.Add(time.Minute)
	ai := success(t, f, req, cmd[2])
	success(t, f, f.Request(), cmd[3])
	pre := f.Image.Snapshots[f.Image.Groups[ai.GroupID].PreSnapshotID]
	if len(f.Image.Snapshots) != 2 || pre == nil || pre.Day != "2026-12-02" || pre.Kind != "auto_ai" || len(pre.Records) != 4 {
		t.Fatal("first AI call must cover next destination day")
	}
	f.Now = f.Now.Add(24 * time.Hour)
	success(t, f, f.Request(), addItems(1)[0])
	if len(f.Image.Snapshots) != 3 {
		t.Fatal("missing next daily")
	}
}
func TestFinalCopiesOldContentAndKeepsPriorFinalAndPrivateRowsScoped(t *testing.T) {
	f, req := aiFixture()
	fixtureVersions(f)
	first, move := moving(f)
	private := f.Seed("expense", "", core.Data{"description": "星原"})
	private.PrivateTo = core.NewID()
	f.Image.Records[private.Key] = private
	save := success(t, f, f.Request(), changes.Command{Name: "createSnapshot", Input: core.Data{"name": "示例之旅"}})
	manual := core.Object(save.Body).String("id")
	edit := success(t, f, req, move)
	makeFinal := changes.Command{Name: "setFinalSnapshot", Target: manual}
	_, err := f.Engine.Execute(t.Context(), req, makeFinal)
	_ = expect(t, err, core.HumanOnly, "")
	a := success(t, f, f.Request(), makeFinal)
	makeFinal.Input = core.Data{"name": "星原"}
	b := success(t, f, f.Request(), makeFinal)
	if save.GroupID == "" || a.GroupID == b.GroupID || len(f.Image.Snapshots) != 4 {
		t.Fatal("missing immutable marker or earlier version")
	}
	err = f.Engine.ReadSnapshots(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		ss := v.Snapshots()
		if len(ss) != 4 || !ss[0].CurrentFinal || ss[1].CurrentFinal || ss[2].Kind != "auto_ai" || ss[3].ID != manual || *ss[1].Name != "示例之旅" {
			t.Fatal("wrong older final")
		}
		final, ok := v.Final()
		if !ok || final.ID != core.Object(b.Body).String("id") || *final.Name != "星原" || final.View.Revision(first.Key) != 1 || v.Revision(first.Key) != 2 || len(final.View.List("expense")) != 0 {
			t.Fatal("did not preserve old visible content")
		}
		source, ok := v.Origin(first.Key, 2)
		if !ok || source.GroupID != edit.GroupID || source.Actor["via"] != "mcp" || source.Actor["ai_connection_id"] != req.Actor.AIConnectionID {
			t.Fatal("wrong origin")
		}
		_, cause := v.Snapshot(core.NewID())
		_ = expect(t, cause, core.NotFound, "")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Image.Snapshots[manual].Records) != 4 {
		t.Fatal("complete snapshot required even for private records")
	}
}
func TestRestoreOneFieldMakesUndoableGroupAndKeepsPreRestoreSnapshot(t *testing.T) {
	f, _ := aiFixture()
	fixtureVersions(f)
	first, move := moving(f)
	snapshot := success(t, f, f.Request(), changes.Command{Name: "createSnapshot", Input: core.Data{"name": "示例之旅"}})
	move.Input["title"] = "星原"
	success(t, f, f.Request(), move)
	restore := changes.Command{Name: "restoreSnapshot", Target: core.Object(snapshot.Body).String("id"), Input: core.Data{"id": first.ID, "field": "title"}}
	r := success(t, f, f.Request(), restore)
	current := f.Image.Records[first.Key]
	if !core.Object(r.Body).Bool("ok") || current.Data["title"] != "雾川" || current.Data["date"] != move.Input["date"] || current.Version != 3 ||
		len(f.Delta.AddSnapshots) != 1 || f.Delta.AddSnapshots[0].Kind != "auto_restore" || f.Delta.AddSnapshots[0].Records[first.Key].Data["title"] != "星原" {
		t.Fatal("restore modified unrelated fields or lost earlier state")
	}
	undo(t, f, r.GroupID)
	if f.Image.Records[first.Key].Data["title"] != "星原" || f.Image.Records[first.Key].Version != 4 {
		t.Fatal("undo did not restore previous value")
	}
	for _, field := range []string{"_hidden", "unknown"} {
		restore.Input["field"] = field
		_, err := f.Engine.Execute(t.Context(), f.Request(), restore)
		if expect(t, err, core.InvalidRequest, "").Fields[0] != "field" {
			t.Fatal("invalid restore field")
		}
	}
}
func TestSnapshotHeldMarkerIsPublishedOnlyAtApproval(t *testing.T) {
	f, req := aiFixture()
	fixtureVersions(f)
	req.Actor.Connection.HoldChanges = true
	saved := heldResult(t, success(t, f, req, changes.Command{Name: "createSnapshot", Input: core.Data{"name": "雾川"}}))
	g := f.Image.Groups[saved]
	if len(g.Pending) != 1 || len(f.Image.Snapshots) != 1 || f.Image.Snapshots[g.PreSnapshotID] == nil {
		t.Fatal("named marker was visible early")
	}
	op := g.Pending[0]
	success(t, f, f.Request(), changes.Command{Name: "confirmChangeSet", Target: saved})
	s := f.Image.Snapshots[op.After.ID]
	if s == nil || s.Kind != "manual" || *s.Name != "雾川" || f.Image.Groups[saved].Ops[0].ID != op.ID {
		t.Fatal("marker identity not preserved")
	}
	if _, exists := f.Image.Records[op.After.Key]; exists {
		t.Fatal("snapshot must not be an editable entity")
	}
}
