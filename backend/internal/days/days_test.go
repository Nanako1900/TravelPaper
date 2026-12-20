package days

import (
	"bytes"
	"errors"
	"io/fs"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

const first = "2026-12-01"

func fixture() *testkit.Fixture {
	f := testkit.New()
	f.Seed("book", f.BookID, core.Data{"start_date": first, "end_date": "2026-12-03"})
	Register(f.Engine)
	return f
}

func write(t *testing.T, f *testkit.Fixture, date string, ver int64, data core.Data) (changes.Result, error) {
	t.Helper()
	return f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "patchDay", Target: date, Version: &ver, Input: data})
}

func TestFirstEditAndConflictUseTheSameDaySummary(t *testing.T) {
	f := fixture()
	st := f.Seed("item", "", core.Data{"date": first, "type": "stay", "title": "星原", "stay": core.Data{"check_in_date": first, "check_out_date": "2026-12-03"}})
	got, err := write(t, f, first, 0, core.Data{"title": "雾川", "city": "星原"})
	want := core.Data{"date": first, "city": "星原", "title": "雾川", "photo_id": nil, "version": 1, "drift": 0, "updated_by_member_id": f.Actor.MemberID, "stay_item_id": st.ID, "stay_title": "星原", "item_count": 1}
	if err != nil || !reflect.DeepEqual(got.Body, want) {
		t.Fatalf("first %v %v", got, err)
	}
	_, err = write(t, f, first, 0, core.Data{"title": nil})
	conflict, ok := errors.AsType[*core.Error](err)
	if !ok || conflict.Code != core.VersionConflict || !reflect.DeepEqual(conflict.Current, want) {
		t.Fatalf("current %v", conflict)
	}
	// A stale editor must see the authoritative record before field validation.
	_, err = write(t, f, first, 0, core.Data{"title": false})
	if stale, valid := errors.AsType[*core.Error](err); !valid || stale.Code != core.VersionConflict || !reflect.DeepEqual(stale.Current, want) {
		t.Fatal("stale edit was validated against a version the writer never saw")
	}
	if err = f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		rows, e := List(v)
		if e != nil || len(rows) != 3 || !reflect.DeepEqual(rows[0], want) || rows[1]["stay_item_id"] != st.ID || rows[1]["item_count"] != 0 || rows[2]["stay_item_id"] != nil || rows[2]["stay_title"] != nil {
			t.Fatalf("days %v %v", rows, e)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	got, err = write(t, f, first, 1, core.Data{"title": nil})
	want["title"], want["version"] = nil, 2
	if err != nil || !reflect.DeepEqual(got.Body, want) {
		t.Fatalf("merge %v %v", got, err)
	}
}

func TestFirstDayEditRequiresZeroAndUndoPreservesVersions(t *testing.T) {
	f := fixture()
	_, err := write(t, f, first, 1, core.Data{"title": "雾川"})
	conflict, ok := errors.AsType[*core.Error](err)
	if !ok || conflict.Code != core.VersionConflict || core.Object(conflict.Current)["version"] != 0 || core.Object(conflict.Current)["updated_by_member_id"] != nil {
		t.Fatalf("conflict %+v", conflict)
	}
	r, err := write(t, f, first, 0, core.Data{"title": "雾川"})
	if err != nil {
		t.Fatal(err)
	}
	undo, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "revertChangeSet", Target: r.GroupID})
	if err != nil || undo.GroupID == "" {
		t.Fatal("undo first patch")
	}
	day := f.Image.Records[core.Key{Kind: "day", ID: first}]
	if day.Version != 2 || day.DeletedAt != nil || day.Data["title"] != nil {
		t.Fatal(day)
	}
	f.Seed("book", f.BookID, core.Data{"start_date": "2026-12-02", "end_date": "2026-12-03"})
	redo, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "revertChangeSet", Target: undo.GroupID})
	if err != nil || redo.GroupID != "" {
		t.Fatal("restored outside book")
	}
}

func TestHeldDayRejectsUnknownFieldsAndAppliesCityChanges(t *testing.T) {
	f := fixture()
	if _, err := write(t, f, first, 0, core.Data{"title": "示例之旅", "city": "雾川"}); err != nil {
		t.Fatal(err)
	}
	day := f.Image.Records[core.Key{Kind: "day", ID: first}]
	id := f.Propose(day, "other", "星原")
	opID := f.Image.Groups[id].Pending[0].ID
	got, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "confirmChangeSet", Target: id})
	if err != nil {
		t.Fatal(err)
	}
	body := core.Object(got.Body)
	want := []core.Data{{"op_id": opID, "outcome": "skipped", "reason": "changed_since"}}
	if body["status"] != "discarded" || !reflect.DeepEqual(body["skipped"], want) ||
		len(f.Delta.Ops) != 0 || !reflect.DeepEqual(f.Image.Records[day.Key], day) {
		t.Fatalf("unknown day field: status=%v, skipped=%v, writes=%d", body["status"], body["skipped"], len(f.Delta.Ops))
	}

	id = f.Propose(day, "city", "星原")
	got, err = f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "confirmChangeSet", Target: id})
	if err != nil || core.Object(got.Body)["status"] != "applied" {
		t.Fatalf("valid held day change failed: %v", err)
	}
	if next := f.Image.Records[day.Key]; next.Version != day.Version+1 || next.Data["city"] != "星原" || next.Data["title"] != day.Data["title"] {
		t.Fatal("city change did not preserve the day title and advance the version")
	}
}

func TestDayPatchRejectsInvalidFieldsWithoutSaving(t *testing.T) {
	f := fixture()
	for _, tc := range []struct {
		d     core.Data
		field string
	}{
		{core.Data{}, "body"}, {core.Data{"date": first}, "body"}, {core.Data{"title": " "}, "title"}, {core.Data{"city": strings.Repeat("川", 41)}, "city"}, {core.Data{"photo_id": false}, "photo_id"},
	} {
		_, err := write(t, f, first, 0, tc.d)
		e, ok := errors.AsType[*core.Error](err)
		if !ok || e.Code != core.InvalidRequest || !reflect.DeepEqual(e.Fields, []string{tc.field}) {
			t.Errorf("input %v: %v", tc.d, e)
		}
	}
	for _, tc := range []struct {
		date string
		d    core.Data
	}{{"2026-12-04", core.Data{"title": "星原"}}, {first, core.Data{"photo_id": core.NewID()}}} {
		_, err := write(t, f, tc.date, 0, tc.d)
		if e, ok := errors.AsType[*core.Error](err); !ok || e.Code != core.NotFound {
			t.Error(err)
		}
	}
	if len(f.Image.Groups) != 0 {
		t.Fatal("invalid edit committed")
	}
}
func TestBrokenDaySpanIncludesModuleStepAndSafeReason(t *testing.T) {
	f := fixture()
	f.Seed("book", f.BookID, core.Data{"start_date": "雾川", "end_date": first})
	err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error { _, cause := List(v); return cause })
	if !errors.Is(err, fs.ErrInvalid) {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	diagnostic.Failure(diagnostic.New(&buf, slog.LevelInfo, "", ""), "handle request", err)
	s := buf.String()
	if !strings.Contains(s, `"modules":["changes","days"]`) || !strings.Contains(s, "read calendar span") || !strings.Contains(s, "invalid argument") || strings.Contains(s, "雾川") {
		t.Error(s)
	}
	t.Log(s)
}
