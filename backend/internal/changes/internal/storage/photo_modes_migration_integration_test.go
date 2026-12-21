//go:build integration

package storage

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/store"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func (f fixture) photoRecord(key string) core.Record {
	return f.record("attachment", "", core.Data{
		"role": "photo", "visibility": "book", "target": core.Data{"type": "book", "id": f.BookID},
		"_object": key, "_digest": fileDigest, "mime": "image/jpeg", "size": 64,
		"filename": "示例之旅.jpg", "taken_at": nil, "uploaded_by_member_id": f.member,
		"photo": core.Data{"origin": "own", "source_name": "阿树", "source_url": nil},
	})
}

// Album covers use an intentionally compact credit. The album reader
// supplies ordinary fields only when projecting a response, never in storage.
func TestPhotoMigrationPreservesCompactAlbumCreditsAndHistory(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f := newBook(t, repo)
	f.History, f.Snapshots, f.Replay = true, true, fingerprint()
	downgradeTo(t, pool, 12)
	r := f.photoRecord(f.stage(t, repo))
	r.Data["target"] = core.Data{"type": "day", "id": "2026-12-01"}
	r.Data["_source_only"] = true
	delete(core.Object(r.Data["photo"]), "source_url")
	g := f.group()
	operation(g, "create", nil, r)
	g.Ops[0].Fields = []core.Data{{"name": "photo", "before": nil, "after": r.Data["photo"]}}
	snap := f.snapshot("final", r)
	memo := &state.Memo{Request: f.Replay.Request, MemberID: f.member, Status: 200, Body: []byte(
		`{"ops":[{"entity":"attachment","fields":[{"name":"photo","before":null,"after":{"origin":"own","source_name":"阿树"}}]}]}`)}
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{
		Records: []core.Record{r}, Groups: []*state.Group{g}, Ops: g.Ops,
		AddSnapshots: []*state.Snapshot{snap}, Memo: memo,
	}))
	before := read(t, repo, f.Scope)
	testdb.Require(t, store.Migrate(t.Context(), pool, "up"))
	if !reflect.DeepEqual(before, read(t, repo, f.Scope)) {
		t.Fatal("upgrade changed compact album source, history or replay")
	}
	downgradeTo(t, pool, 12)
	if !reflect.DeepEqual(before, read(t, repo, f.Scope)) {
		t.Fatal("rollback changed compact album source, history or replay")
	}
}

func (f fixture) routeRecord(mode string) core.Record {
	return f.record("leg", "", core.Data{"date": "2026-12-01", "mode": mode,
		"from_item_id": nil, "to_item_id": core.NewID(), "minutes": 20, "cost_per_person": false})
}

// Compare whole rows and operations so that rewriting an allowlisted key
// cannot accidentally rewrite another field, a target, ownership or a version.
func TestPhotoSourcesAndLegModesMigrateHistoryTwice(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f := newBook(t, repo)
	f.History, f.Snapshots = true, true
	downgradeTo(t, pool, 12)

	photo, share := f.photoRecord(f.stage(t, repo)), f.share()
	own := core.Object(photo.Data["photo"])
	external := core.Data{"origin": "external", "source_name": "雾川", "source_url": "https://example.org/"}
	legacy := func(d core.Data, author, license any) core.Data {
		d = core.Clone(d)
		d["author"], d["license"] = author, license
		return d
	}
	include := func(enabled any) core.Data {
		d := core.Data{"ledger": true, "journals": false}
		if enabled != nil {
			d["external_photos"] = enabled
		}
		return d
	}
	opaque := core.Data{"mode": "subway", "author": "小禾", "license": "CC0", "photo": legacy(own, "阿树", nil),
		"include": include(true), "tags": []any{"jr", "author"}, "amount": json.Number("9007199254740993")}
	page := f.record("page", "", core.Data{"title": "星原", "body": opaque})
	type pair [2]any
	edits := []struct {
		r                      core.Record
		field                  string
		old, current, rollback pair
	}{
		{photo, "photo", pair{legacy(own, "小禾", "CC0"), legacy(external, "小禾", "CC0")},
			pair{own, external}, pair{legacy(own, "阿树", nil), legacy(external, "雾川", rollbackLicense)}},
		{f.routeRecord("jr"), "mode", pair{"jr", "shinkansen"}, pair{"train", "high_speed_rail"}, pair{"jr", "shinkansen"}},
		{f.routeRecord("walk"), "mode", pair{"walk", "subway"}, pair{"walk", "metro"}, pair{"walk", "subway"}},
		{share, "include", pair{include(false), include(true)}, pair{include(nil), include(nil)}, pair{include(false), include(false)}},
		{page, "body", pair{nil, opaque}, pair{nil, opaque}, pair{nil, opaque}},
	}
	g, held, discarded := f.group(), f.group(), f.group()
	var records, frozen []core.Record
	for _, e := range edits {
		prev := core.Clone(e.r)
		prev.Data[e.field] = e.old[0]
		next := core.Clone(prev)
		next.Version, next.Data[e.field] = 2, e.old[1]
		if next.Kind == "attachment" {
			next.DeletedAt = &f.Now
		}
		records = append(records, prev, next)
		frozen = append(frozen, prev)
		op := operation(g, "update", &prev, next)
		g.Ops[op.Seq-1].Fields = []core.Data{{"name": e.field, "before": e.old[0], "after": e.old[1]}}
	}
	for _, group := range []*state.Group{held, discarded} {
		group.Status, group.Via, group.ConnectionID = "held", core.MCP, core.NewID()
		group.Pending = core.Clone(g.Ops)
		for i := range group.Pending {
			group.Pending[i].GroupID, group.Pending[i].ID = group.ID, core.NewID()
		}
	}
	discarded.Status = "discarded"
	snap := f.snapshot("final", frozen...)
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{
		Records: records, Groups: []*state.Group{g, held, discarded}, Ops: g.Ops,
		AddSnapshots: []*state.Snapshot{snap}, AddTrash: []state.Trash{trashFor(records[1])},
	}))
	for _, direction := range []string{"up", "down", "up"} {
		if direction == "down" {
			downgradeTo(t, pool, 12)
		} else {
			testdb.Require(t, store.Migrate(t.Context(), pool, direction))
		}
		img := read(t, repo, f.Scope)
		for i, e := range edits {
			values := e.current
			if direction == "down" {
				values = e.rollback
			}
			prev, next := core.Clone(records[i*2]), core.Clone(records[i*2+1])
			prev.Data[e.field], next.Data[e.field] = values[0], values[1]
			if !reflect.DeepEqual(img.Records[e.r.Key], core.Clone(next)) {
				t.Fatalf("%s: changed or stale %s record", direction, e.r.Kind)
			}
			if !reflect.DeepEqual(img.Snapshots[snap.ID].Records[e.r.Key], core.Clone(prev)) {
				t.Fatalf("%s: changed or stale %s snapshot", direction, e.r.Kind)
			}
			for _, group := range []*state.Group{g, held, discarded} {
				source, got := group.Pending, img.Groups[group.ID].Pending
				if group == g {
					source, got = group.Ops, img.Groups[group.ID].Ops
				}
				want := source[i]
				want.Before, want.After = &prev, next
				want.Fields = []core.Data{{"name": e.field, "before": values[0], "after": values[1]}}
				if len(got) != len(source) || !reflect.DeepEqual(got[i], core.Clone(want)) {
					t.Fatalf("%s: %s %s images or fields out of sync", direction, group.Status, e.r.Kind)
				}
			}
		}
		wantShareLookup(t, repo, share.Data.String("_digest"), f.BookID)
		wantFile(t, pool, f, photo.Data.String("_object"), "ready")
		if len(img.Trash) != 1 {
			t.Fatal("migration lost the deleted photo")
		}
		_, err := pool.Exec(t.Context(), "UPDATE tp_snapshots SET records=records")
		wantConstraint(t, err, "23514", "tp_snapshots_immutable")
	}
}

func TestPhotoSourcesAndLegModesMigrateReplayBodies(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f := newBook(t, repo)
	downgradeTo(t, pool, 12)
	// The retry cache stores response bytes, not the entity's storage shape.
	const field = `{"ops":[{"entity":"attachment","fields":[{"name":"photo","before":null,"after":`
	const results = `{"results":[{"role":"photo","photo":`
	const others = `},{"mode":"equal"}]}`
	for i, tc := range []struct{ old, want, rollback string }{
		{`{"role":"photo","photo":{"origin":"external","source_name":"雾川","source_url":"https://example.org/","author":"阿树","license":"CC0"}}`,
			`{"role":"photo","photo":{"origin":"external","source_name":"雾川","source_url":"https://example.org/"}}`,
			`{"role":"photo","photo":{"origin":"external","source_name":"雾川","source_url":"https://example.org/","author":"雾川","license":"` + rollbackLicense + `"}}`},
		{`{"mode":"subway","date":"2026-12-01","from_item_id":null,"to_item_id":"x"}`,
			`{"mode":"metro","date":"2026-12-01","from_item_id":null,"to_item_id":"x"}`, ""},
		{`{"mo\u0064e":"jr","date":"2026-12-01","from_item_id":null,"to_item_id":"x"}`,
			`{"mode":"train","date":"2026-12-01","from_item_id":null,"to_item_id":"x"}`, ""},
		{`{"enabled":true,"mode":"live","include":{"external_photos":true,"ledger":true}}`,
			`{"enabled":true,"mode":"live","include":{"ledger":true}}`,
			`{"enabled":true,"mode":"live","include":{"external_photos":false,"ledger":true}}`},
		{field + `{"origin":"own","source_name":"阿树","source_url":null,"author":"小禾","license":null}}]}]}`,
			field + `{"origin":"own","source_name":"阿树","source_url":null}}]}]}`,
			field + `{"origin":"own","source_name":"阿树","source_url":null,"author":"阿树","license":null}}]}]}`},
		{`{"change_set":{"ops":[{"entity":"leg","fields":[{"name":"mode","before":"jr","after":"shinkansen"}]}]}}`,
			`{"change_set":{"ops":[{"entity":"leg","fields":[{"name":"mode","before":"train","after":"high_speed_rail"}]}]}}`, ""},
		{results + `{"origin":"ai_generated","source_name":"星原","source_url":"https://example.org/","author":"小禾","license":"CC0"}` + others,
			results + `{"origin":"ai_generated","source_name":"星原","source_url":"https://example.org/"}` + others,
			results + `{"origin":"ai_generated","source_name":"星原","source_url":"https://example.org/","author":"星原","license":"` + rollbackLicense + `"}` + others},
		{`{"body": {"role":"photo","photo":{"author":"小禾","license":"CC0"},"mode":"jr","include":{"external_photos":true}}}`, "", ""},
	} {
		f.Replay = fingerprint()
		f.Replay.Key[1] = byte(i)
		memo := &state.Memo{Request: f.Replay.Request, MemberID: f.member, Status: 201, Body: []byte(tc.old)}
		testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Memo: memo}))
		testdb.Require(t, store.Migrate(t.Context(), pool, "up"))
		got := read(t, repo, f.Scope).Replay
		if tc.want == "" {
			if !reflect.DeepEqual(got, memo) {
				t.Fatal("unrelated memo was rewritten")
			}
		} else {
			requireReplayJSON(t, got, memo, tc.want)
		}
		downgradeTo(t, pool, 12)
		if tc.rollback == "" {
			tc.rollback = tc.old
		}
		requireReplayJSON(t, read(t, repo, f.Scope).Replay, memo, tc.rollback)
	}
}

func TestLegModeRollbackRefusesLoss(t *testing.T) {
	for _, tc := range []struct{ mode, line, constraint string }{
		{"train", "星原", "tp_legs_rollback_line"},
		{"ferry", "", "tp_legs_rollback_mode"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			pool := testdb.New(t)
			repo := New(pool)
			f := newBook(t, repo)
			downgradeTo(t, pool, 13)
			r := f.routeRecord(tc.mode)
			if tc.line != "" {
				r.Data["line"] = tc.line
			}
			// Even a route surviving only in a final cannot be discarded.
			snap := f.snapshot("final", r)
			testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{f.routeRecord("train")}, AddSnapshots: []*state.Snapshot{snap}}))
			before := legacyRows(t, pool)
			wantConstraint(t, store.Migrate(t.Context(), pool, "down"), "23514", tc.constraint)
			countRows(t, pool, "SELECT max(version) FROM tp_schema_migrations", 13)
			if legacyRows(t, pool) != before {
				t.Fatal("rejected rollback partially rewrote other routes")
			}
			_, err := pool.Exec(t.Context(), "UPDATE tp_snapshots SET records=records")
			wantConstraint(t, err, "23514", "tp_snapshots_immutable")
		})
	}
}
