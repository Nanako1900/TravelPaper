package changes_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

type staleShare struct{ *testkit.Fixture }

func (s staleShare) ShareBook(context.Context, string) (state.ShareLink, error) {
	return state.ShareLink{BookID: s.BookID}, nil
}

func TestSharedReadRechecksGrantInAnonymousReadSnapshot(t *testing.T) {
	f := testkit.New()
	f.Now = time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	e := changes.NewWithRepository(staleShare{f})
	digest := strings.Repeat("a", 64)
	base := f.Seed("share", f.BookID, core.Data{"enabled": true, "mode": "live", "_digest": digest, "expires_at": "2026-12-30T01:00:01+01:00"})
	book := core.Key{Kind: "book", ID: f.BookID}
	active := f.Image.Records[book]
	private := f.Seed("expense", "", core.Data{})
	private.PrivateTo = f.Actor.UserID
	f.Image.Records[private.Key] = private
	visited := false
	err := e.ReadShared(t.Context(), digest, nil, func(v *changes.View, settings core.Data) error {
		visited = true
		if !reflect.DeepEqual(v.Actor, core.Actor{Via: core.Share}) || v.BookID != f.BookID || !v.Now.Equal(f.Now) || f.Last.Write || f.Last.UserID != "" || f.Last.History || len(v.List("expense")) > 0 || settings["mode"] != "live" {
			t.Fatal("wrong scope or visible private content")
		}
		return nil
	})
	if err != nil || !visited {
		t.Fatalf("valid link not read: %v", err)
	}
	for _, tc := range []struct {
		name   string
		change func(*core.Record, *core.Record)
	}{
		{"rotated", func(s, _ *core.Record) { s.Data["_digest"] = strings.Repeat("b", 64) }},
		{"disabled", func(s, _ *core.Record) { s.Data["enabled"] = false }},
		{"deleted link", func(s, _ *core.Record) { s.DeletedAt = &f.Now }},
		{"private link", func(s, _ *core.Record) { s.PrivateTo = f.Actor.UserID }},
		{"other book", func(s, _ *core.Record) { s.BookID = core.NewID() }},
		{"deleted book", func(_, b *core.Record) { b.DeletedAt = &f.Now }},
		{"boundary", func(s, _ *core.Record) { s.Data["expires_at"] = "2026-12-30T01:00:00+01:00" }},
		{"expired", func(s, _ *core.Record) { s.Data["expires_at"] = "2026-12-29T23:59:59Z" }},
		{"corrupt deadline", func(s, _ *core.Record) { s.Data["expires_at"] = "2026-12-30" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, b := core.Clone(base), core.Clone(active)
			tc.change(&s, &b)
			f.Image.Records[base.Key], f.Image.Records[book] = s, b
			err := e.ReadShared(t.Context(), digest, nil, func(*changes.View, core.Data) error { t.Fatal("invalid grant reached projection"); return nil })
			_ = expect(t, err, core.NotFound, "")
		})
	}
}

func TestShareHistoryOnlyReportsSwitchAndCannotReinstateCredential(t *testing.T) {
	f := testkit.New()
	before := f.Seed("share", f.BookID, core.Data{"enabled": true, "_digest": strings.Repeat("a", 64), "mode": "live"})
	f.Engine.Register("disableShare", changes.Policy{HumanOnly: true}, func(ed *changes.Editor, _ changes.Command) (changes.Result, error) {
		_, err := ed.Update(before, &before.Version, core.Data{"enabled": false, "mode": "final"})
		return changes.Result{}, err
	})
	group := success(t, f, f.Request(), changes.Command{Name: "disableShare"}).GroupID
	err := f.Engine.ReadHistory(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		g, err := v.Change(group)
		if err != nil {
			return err
		}
		ops, ok := g["ops"].([]core.Data)
		if !ok || len(ops) != 1 {
			t.Fatal("missing share operation")
		}
		want := core.Data{"id": f.Image.Groups[group].Ops[0].ID, "action": "update", "entity": "book", "entity_id": f.BookID, "title": nil, "fields": []core.Data{{"name": "share_enabled", "before": true, "after": false}}, "reverted": false}
		if !reflect.DeepEqual(ops[0], want) {
			t.Fatal("unexpected public share fields")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	result := undo(t, f, group)
	if result.GroupID != "" || outcomes(t, result)[0]["outcome"] != "skipped" || f.Image.Records[before.Key].Data.Bool("enabled") {
		t.Fatal("undo reinstated revoked link")
	}
	for _, s := range f.Image.Snapshots {
		if _, ok := s.Records[before.Key]; ok {
			t.Fatal("saved link in snapshot")
		}
	}
}
