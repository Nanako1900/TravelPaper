package books

import (
	"reflect"
	"testing"

	narrative "github.com/Nanako1900/TravelPaper/backend/internal/book"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func addDatedContent(t *testing.T, f *testkit.Fixture, author changes.Request, kind, date string) changes.Result {
	t.Helper()
	cmd := changes.Command{Name: "writeJournal", Target: date, Input: core.Data{"body_md": "雾川"}}
	if kind == "page" {
		cmd = changes.Command{Name: "createPage", Input: core.Data{"title": "示例之旅", "body_md": "星原", "pinned_date": date}}
	}
	result, err := f.Engine.Execute(t.Context(), author, cmd)
	if err != nil || result.Status != 201 || !core.ValidID(result.GroupID) {
		t.Fatalf("%s returned %+v, %v", cmd.Name, result, err)
	}
	return result
}

func TestBookDatePatchProtectsJournalsAndPinnedPages(t *testing.T) {
	for _, kind := range []string{"journal", "page"} {
		for _, tc := range []struct{ field, cut string }{
			{"start_date", "2026-12-29"},
			{"end_date", "2026-12-31"},
		} {
			t.Run(kind+"/"+tc.field, func(t *testing.T) {
				f := fixture()
				narrative.Register(f.Engine)
				addDatedContent(t, f, second(f), kind, book(f).Data.String(tc.field))
				reject(t, f, f.Request(), update(f, 1, core.Data{tc.field: tc.cut}), core.Rule("date_outside_book"))
			})
		}
		t.Run(kind+"/shift", func(t *testing.T) {
			f := fixture()
			narrative.Register(f.Engine)
			addDatedContent(t, f, second(f), kind, "2026-12-30")
			moved := core.Data{"start_date": "2026-12-31", "end_date": "2027-01-04"}
			reject(t, f, f.Request(), update(f, 1, moved), core.Rule("date_outside_book"))
		})
	}
}

func TestUndoBookDateExtensionRechecksJournalsAndPinnedPages(t *testing.T) {
	for _, kind := range []string{"journal", "page"} {
		for _, tc := range []struct{ field, extra string }{
			{"start_date", "2026-12-27"},
			{"end_date", "2027-01-02"},
		} {
			t.Run(kind+"/"+tc.field, func(t *testing.T) {
				f := fixture()
				narrative.Register(f.Engine)
				author := second(f)
				extended := write(t, f, f.Request(), update(f, 1, core.Data{tc.field: tc.extra}))
				added := addDatedContent(t, f, author, kind, tc.extra)
				skipped(t, f, f.Request(), extended.GroupID)

				write(t, f, author, changes.Command{Name: "revertChangeSet", Target: added.GroupID})
				write(t, f, f.Request(), changes.Command{Name: "revertChangeSet", Target: extended.GroupID})
				if book(f).Data[tc.field] != input()[tc.field] {
					t.Fatal("deleted content prevented undoing the date extension")
				}
			})
		}
	}
}

func TestHeldBookDateChangeRechecksJournalsAndPinnedPages(t *testing.T) {
	for _, kind := range []string{"journal", "page"} {
		t.Run(kind, func(t *testing.T) {
			f := fixture()
			narrative.Register(f.Engine)
			before := core.Clone(book(f))
			group := f.Propose(before, "start_date", "2026-12-29")
			op := f.Image.Groups[group].Pending[0]
			addDatedContent(t, f, second(f), kind, before.Data.String("start_date"))
			result := write(t, f, f.Request(), changes.Command{Name: "confirmChangeSet", Target: group})
			want := []core.Data{{"op_id": op.ID, "outcome": "skipped", "reason": "changed_since"}}
			if !reflect.DeepEqual(book(f), before) || !reflect.DeepEqual(core.Object(result.Body)["skipped"], want) {
				t.Fatalf("expected stale date change to be skipped, got %+v", result.Body)
			}
		})
	}
}

func TestBookRangeAllowsUnpinnedPagesAndIncludesBothBoundaries(t *testing.T) {
	f := fixture()
	narrative.Register(f.Engine)
	page := addDatedContent(t, f, f.Request(), "page", "2026-12-28")
	write(t, f, f.Request(), changes.Command{
		Name: "patchPage", Target: core.Object(page.Body).String("id"), Version: new(int64(1)),
		Input: core.Data{"pinned_date": nil},
	})
	const date = "2026-12-30"
	addDatedContent(t, f, f.Request(), "journal", date)
	addDatedContent(t, f, f.Request(), "page", date)
	write(t, f, f.Request(), update(f, 1, core.Data{"start_date": date, "end_date": date}))
	if book(f).Data["start_date"] != date || book(f).Data["end_date"] != date {
		t.Fatal("expected a one-day book")
	}
}
