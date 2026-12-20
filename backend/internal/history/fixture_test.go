package history_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/book"
	"github.com/Nanako1900/TravelPaper/backend/internal/bookings"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/days"
	"github.com/Nanako1900/TravelPaper/backend/internal/history"
	"github.com/Nanako1900/TravelPaper/backend/internal/itinerary"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/expenses"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/payments"
	"github.com/Nanako1900/TravelPaper/backend/internal/legs"
)

const (
	first  = "2026-12-01"
	second = "2026-12-02"
	last   = "2026-12-03"
)

type trip struct {
	*testkit.Fixture
	peer, ai changes.Request
}

func setup() *trip {
	f := testkit.New()
	f.Now = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	f.Seed("book", f.BookID, core.Data{"title": "示例之旅", "timezone": "UTC", "start_date": first, "end_date": last, "settle_currency": "CNY", "local_currency": "CNY"})
	peer := changes.Request{BookID: f.BookID, Actor: core.Actor{UserID: core.NewID(), Via: core.Web}}
	member := f.Seed("member", "", core.Data{"name": "小禾", "order": 2, "status": "active", "_user_id": peer.Actor.UserID})
	peer.Actor.MemberID = member.ID
	ai := f.Request()
	ai.Actor.Via, ai.Actor.AIConnectionID = core.MCP, core.NewID()
	ai.Actor.Connection = &core.Connection{BookIDs: []string{f.BookID}, ClientName: "团团", Write: true}
	history.Register(f.Engine)
	days.Register(f.Engine)
	itinerary.Register(f.Engine)
	legs.Register(f.Engine)
	bookings.Register(f.Engine)
	expenses.Register(f.Engine)
	payments.Register(f.Engine)
	book.Register(f.Engine)
	f.Engine.CheckSettlement(func(v *changes.View) (bool, error) {
		b, err := ledger.Settlement(v)
		return b.Bool("settled"), err
	})
	return &trip{f, peer, ai}
}

func same(t *testing.T, got, want any) {
	t.Helper()
	g, ge := json.Marshal(got)
	w, we := json.Marshal(want)
	if ge != nil || we != nil || string(g) != string(w) {
		t.Fatalf("got %s (%v), want %s (%v)", g, ge, w, we)
	}
}

func array(t *testing.T, d core.Data, key string) []core.Data {
	t.Helper()
	rows, ok := d[key].([]core.Data)
	if !ok || rows == nil {
		t.Fatalf("missing %s array in %v", key, d)
	}
	return rows
}

func (f *trip) run(t *testing.T, req changes.Request, c changes.Command) changes.Result {
	t.Helper()
	f.Now = f.Now.Add(time.Second)
	out, err := f.Engine.Execute(t.Context(), req, c)
	if err != nil || out.Status < 200 || out.Status > 204 {
		problem, _ := errors.AsType[*core.Error](err)
		t.Fatalf("%s status %d: %v %#v", c.Name, out.Status, err, problem)
	}
	return out
}

func (f *trip) reject(t *testing.T, req changes.Request, c changes.Command, code core.Code, detail string) core.Data {
	t.Helper()
	previous := f.Image
	_, err := f.Engine.Execute(t.Context(), req, c)
	p, ok := errors.AsType[*core.Error](err)
	if !ok || p.Code != code || previous != f.Image {
		t.Fatalf("expected rollback and %s for %s, got %v %#v", code, c.Name, err, p)
	}
	if code == core.InvalidRequest {
		same(t, p.Fields, []string{detail})
	}
	if code == core.RuleViolation && p.Rule != detail {
		t.Fatalf("got %s, want %s", p.Rule, detail)
	}
	return core.Object(p.Current)
}

func (f *trip) read(t *testing.T, a core.Actor, fn func(*changes.View)) {
	t.Helper()
	if err := f.Engine.ReadSnapshots(t.Context(), a, f.BookID, func(v *changes.View) error { fn(v); return nil }); err != nil {
		t.Fatal(err)
	}
}

func (f *trip) diff(t *testing.T, a core.Actor, from, to string, aiOnly bool) core.Data {
	t.Helper()
	var got core.Data
	f.read(t, a, func(v *changes.View) {
		var err error
		got, err = history.Compare(v, from, to, aiOnly)
		if err != nil {
			t.Fatal(err)
		}
	})
	return got
}

func id(result changes.Result) string { return core.Object(result.Body).String("id") }
func number(n int64) *int64           { return &n }

func (f *trip) save(t *testing.T) string {
	t.Helper()
	return id(f.run(t, f.Request(), changes.Command{Name: "createSnapshot", Input: core.Data{"name": "示例之旅"}}))
}

func (f *trip) item(t *testing.T, date, title string) string {
	t.Helper()
	return id(f.run(t, f.Request(), changes.Command{Name: "createItem", Input: core.Data{"date": date, "title": title}}))
}

func (f *trip) row(kind, key string) core.Record {
	return f.Image.Records[core.Key{Kind: kind, ID: key}]
}

func single(source, kind, key string, version int64) changes.Command {
	target := "entity_id"
	if kind == "day" {
		target = "date"
	}
	return changes.Command{Name: "restoreDifference", Version: number(version), Input: core.Data{"from": source, "entity": kind, target: key}}
}

func skipped(kind, key, reason string) core.Data {
	out := core.Data{"entity": kind, "entity_id": key, "date": nil, "reason": reason}
	if kind == "day" {
		out["entity_id"], out["date"] = nil, key
	}
	return out
}

func checkRestore(t *testing.T, r changes.Result, count int, skip ...core.Data) {
	t.Helper()
	var group any
	if count > 0 {
		if !core.ValidID(r.GroupID) {
			t.Fatal("missing change set")
		}
		group = r.GroupID
	} else if r.GroupID != "" {
		t.Fatal("unexpected change set")
	}
	if r.Status != 200 {
		t.Fatalf("status %d", r.Status)
	}
	same(t, r.Body, core.Data{"change_set_id": group, "restored": count, "skipped": append([]core.Data{}, skip...)})
}
