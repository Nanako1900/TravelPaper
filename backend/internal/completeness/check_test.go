package completeness

import (
	"errors"
	"io/fs"
	"maps"
	"reflect"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

const (
	first  = "2026-12-01"
	second = "2026-12-02"
	third  = "2026-12-03"
)

func fixture(start, end string) *testkit.Fixture {
	f := testkit.New()
	f.Seed("book", f.BookID, core.Data{
		"title": "示例之旅", "start_date": start, "end_date": end, "timezone": "Asia/Tokyo",
		"local_currency": "JPY", "settle_currency": "JPY", "archived": false,
	})
	return f
}

func photo(f *testkit.Fixture, kind, id string) core.Record {
	return f.Seed("attachment", "", core.Data{
		"role": "photo", "visibility": "book", "target": core.Data{"type": kind, "id": id},
		"photo": core.Data{"origin": "own", "source_name": "示例之旅", "source_url": "https://example.org/"},
	})
}

func describeDay(f *testkit.Fixture, date string) {
	f.Seed("day", date, core.Data{"city": "雾川", "title": "示例之旅", "photo_id": nil})
	photo(f, "day", date)
}

func item(f *testkit.Fixture, date, sort string, patch core.Data) core.Record {
	d := core.Data{
		"date": date, "sort": sort, "title": "雾川", "type": "sight", "time": core.Data{"kind": "exact", "start": "09:00"},
		"place": core.Data{"name": "雾川", "address": "雾川", "maps_url": nil}, "note": nil,
		"highlight": false, "cover_photo_id": nil, "stay": nil, "transport": nil, "links": []any{},
		"estimate": nil, "estimate_per_person": false, "participant_ids": []any{},
	}
	maps.Copy(d, patch)
	return f.Seed("item", "", d)
}

func read(t *testing.T, f *testkit.Fixture, actor core.Actor, date string) (core.Data, error) {
	t.Helper()
	var report core.Data
	err := f.Engine.Read(t.Context(), actor, f.BookID, func(v *changes.View) error {
		var cause error
		report, cause = Check(v, date)
		return cause
	})
	return report, err
}

func result(date string, issues ...core.Data) core.Data {
	if issues == nil {
		issues = []core.Data{}
	}
	return core.Data{"date": date, "issues": issues}
}

func checkDays(t *testing.T, f *testkit.Fixture, date string, want ...core.Data) {
	t.Helper()
	got, err := read(t, f, f.Actor, date)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, d := range want {
		issues, ok := d["issues"].([]core.Data)
		if !ok {
			t.Fatal("expected day must list issues")
		}
		count += len(issues)
	}
	if !reflect.DeepEqual(got, core.Data{"days": want, "issue_count": count}) {
		t.Fatalf("Check(%q) = %v, want days %v", date, got, want)
	}
}

func TestCheckIncludesBlankAndUneditedDaysInCalendarOrder(t *testing.T) {
	f := fixture(first, third)
	describeDay(f, third)
	item(f, third, "a", nil)
	photo(f, "day", second)
	blank := result(first, core.Data{"code": "missing_day_city"}, core.Data{"code": "missing_day_title"},
		core.Data{"code": "empty_day"}, core.Data{"code": "missing_day_photo"})
	unedited := result(second, core.Data{"code": "missing_day_city"}, core.Data{"code": "missing_day_title"},
		core.Data{"code": "empty_day"})
	checkDays(t, f, "", blank, unedited, result(third))
	checkDays(t, f, first, blank)
	checkDays(t, f, second, unedited)
	checkDays(t, f, third, result(third))
	if f.Last.Write || f.Delta != nil || len(f.Image.Groups) != 0 || len(f.Image.Snapshots) != 0 {
		t.Fatal("check changed the book")
	}
}

func TestCheckIncludesAll366DatesAndLeapDay(t *testing.T) {
	f := fixture("2028-01-01", "2028-12-31")
	got, err := read(t, f, f.Actor, "")
	if err != nil {
		t.Fatal(err)
	}
	days, ok := got["days"].([]core.Data)
	if !ok || len(days) != 366 || got["issue_count"] != 1464 {
		t.Fatalf("days: %d, issues: %v", len(days), got["issue_count"])
	}
	for i, d := range days {
		want := time.Date(2028, time.January, i+1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
		if d["date"] != want {
			t.Fatalf("day %d = %v, want %s", i, d["date"], want)
		}
	}
	checkDays(t, f, "2028-02-29", days[59])
}

func TestCheckRejectsMalformedOrOutsideDatesWithoutResults(t *testing.T) {
	f := fixture(first, third)
	for _, tc := range []struct {
		date string
		want *core.Error
	}{
		{" ", &core.Error{Code: core.InvalidRequest, Fields: []string{"date"}}},
		{"2026-12-1", &core.Error{Code: core.InvalidRequest, Fields: []string{"date"}}},
		{"2026-02-29", &core.Error{Code: core.InvalidRequest, Fields: []string{"date"}}},
		{"2026-11-30", &core.Error{Code: core.NotFound}},
		{"2026-12-04", &core.Error{Code: core.NotFound}},
	} {
		got, err := read(t, f, f.Actor, tc.date)
		problem, ok := errors.AsType[*core.Error](err)
		if got != nil || !ok || !reflect.DeepEqual(problem, tc.want) {
			t.Errorf("date %q: result=%v, error=%#v, want %#v", tc.date, got, problem, tc.want)
		}
	}
}

func TestCheckRejectsCorruptBookCalendar(t *testing.T) {
	for _, span := range [][2]string{{"", third}, {first, "2026-12-32"}, {third, first}, {first, "2027-12-02"}} {
		f := fixture(span[0], span[1])
		if got, err := read(t, f, f.Actor, ""); got != nil || !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("span %v: result=%v, error=%v", span, got, err)
		}
	}
}

func TestCheckReportsOnlyCodesAndIDsForBlankFieldsAndMissingPlace(t *testing.T) {
	f := fixture(first, first)
	f.Seed("day", first, core.Data{"city": "　", "title": " \t", "photo_id": core.NewID()})
	a := item(f, first, "a", core.Data{
		"time": core.Data{"kind": "none"}, "place": nil, "note": "小禾", "highlight": true,
		"cover_photo_id": core.NewID(), "booking_requested": true,
	})
	b := item(f, first, "b", core.Data{"place": core.Data{"name": "星原", "address": " \t　"}})
	checkDays(t, f, "", result(first,
		core.Data{"code": "missing_day_city"}, core.Data{"code": "missing_day_title"}, core.Data{"code": "missing_day_photo"},
		core.Data{"code": "missing_time", "item_id": a.ID}, core.Data{"code": "missing_address", "item_id": a.ID},
		core.Data{"code": "missing_item_photo", "item_id": a.ID}, core.Data{"code": "missing_booking", "item_id": a.ID},
		core.Data{"code": "missing_address", "item_id": b.ID}, missingLeg(a.ID, b.ID)))
}

func TestCheckCountsOnlySharedPhotosMountedOnTheCorrectTarget(t *testing.T) {
	f := fixture(first, second)
	wrong := photo(f, "day", second)
	f.Seed("day", first, core.Data{"city": "雾川", "title": "示例之旅", "photo_id": wrong.ID})
	other := item(f, second, "a", nil)
	wrongItem := photo(f, "item", other.ID)
	r := item(f, first, "a", core.Data{"highlight": true, "cover_photo_id": wrongItem.ID})
	f.Seed("attachment", "", core.Data{"role": "voucher", "visibility": "book", "target": core.Data{"type": "item", "id": r.ID}})
	hidden := photo(f, "item", r.ID)
	hidden.Data["visibility"] = "private"
	photo(f, "book", f.BookID)
	checkDays(t, f, first, result(first, core.Data{"code": "missing_day_photo"}, core.Data{"code": "missing_item_photo", "item_id": r.ID}))
	photo(f, "day", first)
	photo(f, "item", r.ID)
	checkDays(t, f, first, result(first))
}

func TestCheckIgnoresHeldEditsJournalsAndPrivateFilesEvenForOwner(t *testing.T) {
	f := fixture(first, first)
	describeDay(f, first)
	r := item(f, first, "a", core.Data{"highlight": true, "place": nil})
	f.Propose(r, "place", core.Data{"name": "星原", "address": "星原"})
	f.Seed("journal", "", core.Data{"date": first, "body_md": "小禾"})
	inbox := f.Seed("attachment", "", core.Data{"role": "inbox", "visibility": "private", "target": nil, "filename": "团团"})
	inbox.PrivateTo = f.Actor.UserID
	f.Image.Records[inbox.Key] = inbox
	want := result(first, core.Data{"code": "missing_address", "item_id": r.ID}, core.Data{"code": "missing_item_photo", "item_id": r.ID})
	checkDays(t, f, first, want)
	actor := f.Actor
	actor.Via, actor.AIConnectionID = core.MCP, core.NewID()
	actor.Connection = &core.Connection{BookIDs: []string{f.BookID}}
	got, err := read(t, f, actor, first)
	if err != nil || !reflect.DeepEqual(got, core.Data{"days": []core.Data{want}, "issue_count": 2}) {
		t.Fatalf("read-only MCP: %v, %v", got, err)
	}
	if len(f.Image.Groups) != 1 || f.Delta != nil || f.Last.Write {
		t.Fatal("pending changes were touched")
	}
}

func TestCheckDoesNotRunForNonMemberOrOutOfScopeConnection(t *testing.T) {
	f := fixture(first, first)
	other := fixture(first, first)
	restricted := f.Actor
	restricted.Via, restricted.AIConnectionID = core.MCP, core.NewID()
	restricted.Connection = &core.Connection{BookIDs: []string{other.BookID}}
	for _, actor := range []core.Actor{other.Actor, restricted} {
		called := false
		err := f.Engine.Read(t.Context(), actor, f.BookID, func(v *changes.View) error {
			called = true
			_, cause := Check(v, "")
			return cause
		})
		if problem, ok := errors.AsType[*core.Error](err); called || !ok || problem.Code != core.NotFound {
			t.Fatalf("called=%t, error=%v", called, err)
		}
	}
}
