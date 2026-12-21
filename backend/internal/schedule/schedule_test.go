package schedule

import (
	"slices"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

const (
	start  = "2026-12-01"
	second = "2026-12-02"
	third  = "2026-12-03"
)

func fixture() *testkit.Fixture {
	f := testkit.New()
	f.Seed("book", f.BookID, core.Data{"start_date": start, "end_date": third})
	return f
}
func read(t *testing.T, f *testkit.Fixture, fn func(*changes.View)) {
	t.Helper()
	if err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error { fn(v); return nil }); err != nil {
		t.Fatal(err)
	}
}
func TestCalendarAndAdjacencyUseOnlyTheSelectedDay(t *testing.T) {
	f := fixture()
	b := f.Seed("item", "", core.Data{"date": start, "sort": "B"})
	a := f.Seed("item", "", core.Data{"date": start, "sort": "A"})
	c := f.Seed("item", "", core.Data{"date": start, "sort": "C"})
	d := f.Seed("item", "", core.Data{"date": second, "sort": "A"})
	read(t, f, func(v *changes.View) {
		if !InBook(v, start) || !InBook(v, third) || InBook(v, "2026-11-30") || InBook(v, "2026-12-04") || InBook(v, start+"-") {
			t.Fatal("span")
		}
		rows := Items(v, start)
		if len(rows) != 3 || rows[0].ID != a.ID || rows[1].ID != b.ID || rows[2].ID != c.ID {
			t.Fatal("sort")
		}
		for _, p := range [][2]string{{"", a.ID}, {a.ID, b.ID}, {b.ID, c.ID}, {c.ID, ""}} {
			if !Adjacent(rows, p[0], p[1]) {
				t.Error(p)
			}
		}
		for _, p := range [][2]string{{"", ""}, {"", b.ID}, {a.ID, ""}, {b.ID, b.ID}, {a.ID, c.ID}, {b.ID, a.ID}, {a.ID, d.ID}} {
			if Adjacent(rows, p[0], p[1]) {
				t.Error(p)
			}
		}
		if Adjacent(nil, "", a.ID) {
			t.Fatal("absent items")
		}
	})
}
func TestMoveDisplacesOnlyBrokenLegsOnBothDates(t *testing.T) {
	f := fixture()
	item := func(day, key string) string { return f.Seed("item", "", core.Data{"date": day, "sort": key}).ID }
	leg := func(day, from, to string) string {
		return f.Seed("leg", "", core.Data{"date": day, "from_item_id": from, "to_item_id": to}).ID
	}
	a, b, c, d := item(start, "A"), item(start, "B"), item(second, "A"), item(second, "C")
	old, newLeg := leg(start, a, b), leg(second, c, d)
	leg(second, d, "")
	leg(third, a, d)
	read(t, f, func(v *changes.View) {
		moved, _ := v.Get("item", b)
		moved.Data["date"] = second
		broken := Displaced(v, moved)
		if len(broken) != 2 || !slices.ContainsFunc(broken, func(r core.Record) bool { return r.ID == old }) || !slices.ContainsFunc(broken, func(r core.Record) bool { return r.ID == newLeg }) {
			t.Fatalf("broken legs %v", broken)
		}
		moved.DeletedAt = &v.Now
		if got := Displaced(v, moved); len(got) != 1 || got[0].ID != old {
			t.Fatal("delete should not insert")
		}
	})
}
func TestNightPrefersLatestArrivalThenEarlierPositionAndExcludesCheckout(t *testing.T) {
	f := fixture()
	stay := func(day, key string) core.Record {
		return f.Seed("item", "", core.Data{"type": "stay", "sort": key, "date": day, "stay": core.Data{"check_in_date": day, "check_out_date": third}})
	}
	a, b, c := stay(start, "A"), stay(second, "B"), stay(second, "A")
	for _, rows := range [][]core.Record{{a, b, c}, {c, b, a}} {
		if r, ok := Night(rows, start); !ok || r.ID != a.ID {
			t.Error("check-in")
		}
		if r, ok := Night(rows, second); !ok || r.ID != c.ID {
			t.Error("overlap")
		}
		if _, ok := Night(rows, third); ok {
			t.Error("check-out")
		}
	}
}
func TestSyncCreatesOnceAndDetachesWithoutLosingPaid(t *testing.T) {
	f := fixture()
	item := f.Seed("item", "", core.Data{"title": "星原"})
	f.Engine.Register("toggle", changes.Policy{}, func(ed *changes.Editor, c changes.Command) (changes.Result, error) {
		return changes.Result{}, SyncBooking(ed, item, c.Input.Bool("need"))
	})
	toggle := func(need bool) string {
		result, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "toggle", Input: core.Data{"need": need}})
		if err != nil {
			t.Fatal(err)
		}
		return result.GroupID
	}
	id := toggle(true)
	if id == "" || toggle(true) != "" {
		t.Fatal("duplicate creation")
	}
	var b core.Record
	read(t, f, func(v *changes.View) {
		var ok bool
		b, ok = Linked(v, item.ID)
		if !ok || b.Data.String("title") != "星原" || b.Data.String("status") != "todo" || len(v.List("booking")) != 1 {
			t.Fatal("link")
		}
	})
	b.Data["paid"] = core.Data{"currency": "JPY", "amount": 1}
	f.Seed("booking", b.ID, b.Data)
	if toggle(false) == "" || toggle(false) != "" {
		t.Fatal("duplicate detachment")
	}
	read(t, f, func(v *changes.View) {
		r, ok := v.Get("booking", b.ID)
		if !ok || r.Data["item_id"] != nil || core.Object(r.Data["paid"]).String("currency") != "JPY" {
			t.Fatal("lost independent booking")
		}
		if _, ok = Linked(v, ""); ok {
			t.Error("empty id")
		}
	})
}
func TestOnlyBookPhotosInThisBookAreSelectable(t *testing.T) {
	f := fixture()
	r := f.Seed("attachment", "", core.Data{"visibility": "book", "role": "photo"})
	check := func(want bool) {
		f.Image.Records[r.Key] = r
		read(t, f, func(v *changes.View) {
			if Photo(v, r.ID) != want {
				t.Fatalf("want %v", want)
			}
		})
	}
	check(true)
	r.Data["visibility"] = "personal"
	check(false)
	r.Data["visibility"] = "book"
	r.Data["role"] = "receipt"
	check(false)
	r.Data["role"] = "photo"
	r.PrivateTo = f.Actor.UserID
	check(false)
	r.PrivateTo = ""
	r.BookID = core.NewID()
	check(false)
}
func TestBookingMatchesOnlyTheBoundDecision(t *testing.T) {
	first := core.Data{"chosen_candidate_id": core.NewID()}
	secondChoice := core.Data{"chosen_candidate_id": core.NewID()}
	d := core.Data{}
	if !BookingMatches(d, nil) || BookingMatches(d, first) {
		t.Fatal("an old link cannot identify a later choice")
	}
	BindBooking(d, first)
	if !BookingMatches(d, first) || BookingMatches(d, nil) || BookingMatches(d, secondChoice) {
		t.Fatal("changing the choice must invalidate the previous link")
	}
	BindBooking(d, nil)
	if !BookingMatches(d, nil) || BookingMatches(d, first) {
		t.Fatal("detaching must forget the previous choice")
	}
	for _, bad := range []any{nil, "", "雾川", []any{}} {
		d["_candidate_id"] = bad
		if BookingMatches(d, core.Data{"chosen_candidate_id": bad}) {
			t.Fatalf("accepted invalid marker %T", bad)
		}
	}
}
