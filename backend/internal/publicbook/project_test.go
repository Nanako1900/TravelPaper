package publicbook_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/history"
	"github.com/Nanako1900/TravelPaper/backend/internal/publicbook"
)

const (
	first  = "2026-12-28"
	second = "2026-12-29"
	last   = "2026-12-30"
	source = "https://example.org/"
)

var token = strings.Repeat("A", 40) + "_-A"

func fixture() *testkit.Fixture {
	f := testkit.New()
	f.Now = time.Date(2026, 12, 19, 1, 2, 3, 0, time.UTC)
	history.Register(f.Engine)
	f.Seed("book", f.BookID, core.Data{
		"title": "示例之旅", "start_date": first, "end_date": last, "timezone": "Asia/Tokyo",
		"local_currency": "JPY", "settle_currency": "CNY", "cover_photo_id": nil, "archived": false,
	})
	f.Seed("share", f.BookID, core.Data{"enabled": true, "mode": "live", "_digest": "fixture"})
	return f
}

func project(t *testing.T, f *testkit.Fixture, mode string, include core.Data) (core.Data, map[string]core.Record) {
	t.Helper()
	var result core.Data
	var files map[string]core.Record
	err := f.Engine.ReadShared(t.Context(), "fixture", nil, func(v *changes.View, _ core.Data) error {
		var err error
		result, files, err = publicbook.Project(v, core.Data{"mode": mode, "include": include}, token)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return result, files
}

func revise(f *testkit.Fixture, key core.Key, change func(*core.Record)) {
	r := core.Clone(f.Image.Records[key])
	r.Version++
	change(&r)
	f.Image.Records[key] = r
}

func finalize(t *testing.T, f *testkit.Fixture) {
	t.Helper()
	s, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "createSnapshot", Input: core.Data{"name": "星原"}})
	if err != nil {
		t.Fatal(err)
	}
	f.Now = f.Now.Add(time.Hour)
	_, err = f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "setFinalSnapshot", Target: core.Object(s.Body).String("id")})
	if err != nil {
		t.Fatal(err)
	}
}

func equalJSON(t *testing.T, got, want any) {
	t.Helper()
	a, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatalf("got %s\nwant %s", a, b)
	}
}

func list(t *testing.T, d core.Data, key string) []core.Data {
	t.Helper()
	rows, ok := d[key].([]core.Data)
	if !ok || rows == nil {
		t.Fatalf("expected array for %s, got %T", key, d[key])
	}
	return rows
}

func assertMissing(t *testing.T, v *changes.View, mode, path string) {
	t.Helper()
	book, files, err := publicbook.Project(v, core.Data{"mode": mode}, path)
	domain, ok := errors.AsType[*core.Error](err)
	if !ok || domain.Code != core.NotFound || domain.Current != nil || book != nil || files != nil {
		t.Fatalf("missing or invalid source exposed a result, error %v", err)
	}
}

func TestRejectsOtherActorsBadTokensAndMissingFinal(t *testing.T) {
	f := fixture()
	if err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		assertMissing(t, v, "live", token)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	err := f.Engine.ReadShared(t.Context(), "fixture", nil, func(v *changes.View, _ core.Data) error {
		assertMissing(t, v, "final", token)
		assertMissing(t, v, "future", token)
		for _, bad := range []string{"", token[:42], token + "A", "/" + token[1:], token[:42] + "?"} {
			assertMissing(t, v, "live", bad)
		}
		for _, actor := range []core.Actor{
			{Via: core.Web}, {Via: core.MCP}, {Via: core.Share, UserID: f.Actor.UserID},
			{Via: core.Share, MemberID: f.Actor.MemberID}, {Via: core.Share, Account: &core.User{}},
		} {
			other := *v
			other.Actor = actor
			assertMissing(t, &other, "live", token)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMalformedRequiredBookAndMemberFieldsFailClosed(t *testing.T) {
	for _, tc := range []struct {
		key string
		bad any
	}{
		{"title", core.Data{"private": true}}, {"timezone", "Local"}, {"timezone", "unknown/zone"}, {"timezone", "../UTC"},
		{"local_currency", "jpy"}, {"settle_currency", []any{"CNY"}}, {"start_date", "2026-02-29"},
		{"end_date", "2026-12-27"}, {"end_date", "2027-12-29"},
		{"color", -1}, {"color", 2147483648}, {"name", strings.Repeat("雾", 21)},
	} {
		t.Run(tc.key, func(t *testing.T) {
			f := fixture()
			k := core.Key{Kind: "book", ID: f.BookID}
			if tc.key == "color" || tc.key == "name" {
				k = core.Key{Kind: "member", ID: f.Actor.MemberID}
			}
			revise(f, k, func(r *core.Record) { r.Data[tc.key] = tc.bad })
			if err := f.Engine.ReadShared(t.Context(), "fixture", nil, func(v *changes.View, _ core.Data) error {
				assertMissing(t, v, "live", token)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestTooManyActiveMembersDoesNotPublishAnIncorrectHeadcount(t *testing.T) {
	f := fixture()
	for i := range 12 {
		f.Seed("member", "", core.Data{"name": "小禾", "status": "active", "order": i + 2, "color": i + 1})
	}
	if err := f.Engine.ReadShared(t.Context(), "fixture", nil, func(v *changes.View, _ core.Data) error {
		assertMissing(t, v, "live", token)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestFinalUsesOnlyAgreedContentAndFinalizationTime(t *testing.T) {
	f := fixture()
	page := f.Seed("page", "", core.Data{"kind": "page", "title": "星原", "body_md": "雾川", "sort": "a", "pinned_date": second})
	f.Seed("day", first, core.Data{"city": "雾川"})
	f.Seed("item", "", core.Data{"date": first, "sort": "a", "type": "shop", "title": "星原", "time": core.Data{"kind": "none"}})
	f.Seed("rate", "", core.Data{"currency": "JPY", "rate": "0.05"})
	bill := expense(f, "shop", 101, "JPY", "refunded", 1)
	include := core.Data{"ledger": true, "tax_refunds": true}
	before, _ := project(t, f, "live", include)
	finalize(t, f)
	setAt := f.Now
	f.Now = f.Now.Add(time.Hour)
	revise(f, core.Key{Kind: "book", ID: f.BookID}, func(r *core.Record) { r.Data["title"] = "星原" })
	revise(f, core.Key{Kind: "member", ID: f.Actor.MemberID}, func(r *core.Record) { r.Data["name"] = "小禾" })
	revise(f, core.Key{Kind: "day", ID: first}, func(r *core.Record) { r.Data["city"] = "星原" })
	revise(f, page.Key, func(r *core.Record) { r.Data["kind"] = "original" })
	revise(f, bill.Key, func(r *core.Record) { r.DeletedAt = &f.Now })
	f.Seed("item", "", core.Data{"date": second, "sort": "b", "type": "food", "title": "雾川", "time": core.Data{"kind": "none"}})
	live, _ := project(t, f, "live", include)
	if live["title"] != "星原" || live["final_set_at"] != nil || len(list(t, live, "pages")) != 0 || len(list(t, list(t, live, "days")[1], "items")) != 1 {
		t.Fatal("live read did not follow edits")
	}
	frozen, _ := project(t, f, "final", include)
	before["mode"], before["final_set_at"] = "final", setAt.Format(time.RFC3339Nano)
	equalJSON(t, frozen, before)
	for _, snap := range f.Image.Snapshots {
		if snap.Kind == "final" {
			snap.Hidden = true
		}
	}
	if err := f.Engine.ReadShared(t.Context(), "fixture", nil, func(v *changes.View, _ core.Data) error {
		assertMissing(t, v, "final", token)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
