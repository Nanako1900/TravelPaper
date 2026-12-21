//go:build integration

package storage

import (
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/store"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

// Only the engine's successful replies are guaranteed to be marshalled JSON.
// The database also permits NULL, arbitrary bytes and statuses up to 599.
func TestPhotoMigrationsPreserveOpaqueReplies(t *testing.T) {
	for _, step := range []struct {
		name, direction string
		version         int
	}{
		{"upgrade", "up", 13},
		{"rollback", "down", 14},
		{"candidate_rollback", "down", 15},
	} {
		t.Run(step.name, func(t *testing.T) {
			pool := testdb.New(t)
			repo := New(pool)
			f := newBook(t, repo)
			downgradeTo(t, pool, step.version)
			memos := []state.Memo{
				{Status: 204, Body: nil},
				{Status: 204, Body: []byte{}},
				{Status: 200, Body: []byte("null\n")},
				{Status: 201, Body: []byte("  \"mode\"  ")},
				{Status: 201, Body: []byte(`not JSON "mode" candidate`)},
				{Status: 201, Body: []byte("{\"photo\":\"\xffdecide_by\"}")},
				{Status: 201, Body: []byte("{\"line\":\"\x00candidate\"}")},
				{Status: 200, Body: []byte(`{"mode":"jr","candidate":"\u0000"}`)},
				{Status: 200, Body: []byte(`{"include": "candidate","n":1e999999}`)},
				{Status: 201, Body: []byte(`{"mode": "equal", "line": "candidate", "results":{"mode":"jr"}}`)},
				{Status: 201, Body: []byte(`{"ops":[{"entity":"item","fields":"candidate"}]}`)},
				{Status: 200, Body: []byte(`{"body":{"mode": "subway","author":"阿树","include":{"external_photos":true}}}`)},
				{Status: 400, Body: []byte(`{"error":{"code":"invalid_request","message":"invalid request","details":{"fields":["mode","photo","candidate","decide_by"]}}}`)},
				{Status: 409, Body: []byte(`{"error":{"code":"version_conflict","message":"version conflict","details":{"current":{"mode":"jr","body":"candidate","photo":"雾川"}}}}`)},
				{Status: 409, Body: []byte(`{"error":{"code":"version_conflict","details":{"current":{"role":"photo","photo":{"author":"阿树"},"results":[{"mode":"live","enabled":true,"include":{"external_photos":true}}]}}}}`)},
				{Status: 409, Body: []byte(`{"error":{"code":"other","details":{"current":{"candidates":["小禾"]}}},"mode":"live","enabled":true,"include":{"external_photos":true}}`)},
				{Status: 422, Body: []byte(`{"error":{"code":"rule_violation","message":"rule violation","details":{"rule":"candidate_required"}}}`)},
				{Status: 503, Body: []byte(`{"candidates":["雾川"],"role":"photo","photo":{"author":"阿树","license":"CC0"}}`)},
				{Status: 599, Body: []byte(`invalid "include" candidate response`)},
			}
			for i := range memos {
				f.Replay = fingerprint()
				f.Replay.Key[1] = byte(i)
				memos[i].Request, memos[i].MemberID = f.Replay.Request, f.member
				testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Memo: &memos[i]}))
			}
			before := legacyRows(t, pool)
			testdb.Require(t, store.Migrate(t.Context(), pool, step.direction))
			if legacyRows(t, pool) != before {
				t.Fatal("migration changed bytes or metadata in an unrelated replay")
			}
			for i := range memos {
				f.Replay.Key[1] = byte(i)
				got := read(t, repo, f.Scope).Replay
				if !reflect.DeepEqual(got, &memos[i]) {
					t.Fatalf("replay %d no longer reads back exactly", i)
				}
				if got.Status >= 400 && got.Status < 500 {
					var envelope core.Data
					testdb.Require(t, core.Decode(got.Body, &envelope))
					if core.Object(envelope["error"]).String("code") == "" {
						t.Fatalf("replay %d lost its error code", i)
					}
				}
			}
		})
	}
}

func TestLegRollbackGuardsLiveAndCachedRoutes(t *testing.T) {
	for _, source := range []string{"live", "success", "conflict"} {
		t.Run(source, func(t *testing.T) {
			pool := testdb.New(t)
			repo := New(pool)
			f := newBook(t, repo)
			downgradeTo(t, pool, 14)
			delta := &state.Delta{Records: []core.Record{f.routeRecord("metro")}}
			if source == "live" {
				delta.Records = append(delta.Records, f.routeRecord("bike"))
			} else {
				f.Replay = fingerprint()
				status := 201
				body := `{"mode":"bike","date":"2026-12-01","from_item_id":null,"to_item_id":"0195f000-0000-7000-8000-000000000001"}`
				if source == "conflict" {
					status = 409
					body = `{"error":{"code":"version_conflict","message":"version conflict","details":{"current":` + body + `}}}`
				}
				delta.Memo = &state.Memo{Request: f.Replay.Request, MemberID: f.member, Status: status, Body: []byte(body)}
			}
			testdb.Require(t, write(t, repo, f.Scope, delta))
			before := legacyRows(t, pool)
			wantConstraint(t, store.Migrate(t.Context(), pool, "down"), "23514", "tp_legs_rollback_mode")
			if legacyRows(t, pool) != before {
				t.Fatal("a rejected downgrade rewrote live or cached routes")
			}
		})
	}
}

func TestPhotoMigrationsRecognizeConflictCurrentOnly(t *testing.T) {
	const start = `{"error":{"code":"version_conflict","message":"version conflict","details":{"current":`
	const end = `,"fields":["mode","photo","include"]}}}`
	const oldPhoto = `{"role":"photo","photo":{"origin":"external","source_name":"雾川","source_url":"https://example.org/","author":"小禾","license":"CC0"}}`
	const currentPhoto = `{"role":"photo","photo":{"origin":"external","source_name":"雾川","source_url":"https://example.org/"}}`
	const rolledPhoto = `{"role":"photo","photo":{"origin":"external","source_name":"雾川","source_url":"https://example.org/","author":"雾川","license":"` + rollbackLicense + `"}}`
	const oldLeg = `{"mode":"jr","date":"2026-12-01","from_item_id":null,"to_item_id":"0195f000-0000-7000-8000-000000000001"}`
	const currentLeg = `{"mode":"train","date":"2026-12-01","from_item_id":null,"to_item_id":"0195f000-0000-7000-8000-000000000001"}`
	for _, tc := range []struct{ name, old, current, rollback string }{
		{"photo", oldPhoto, currentPhoto, rolledPhoto},
		{"leg", oldLeg, currentLeg, oldLeg},
		{"share", `{"mode":"live","enabled":true,"include":{"external_photos":true}}`,
			`{"mode":"live","enabled":true,"include":{}}`, `{"mode":"live","enabled":true,"include":{"external_photos":false}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := testdb.New(t)
			repo := New(pool)
			f := newBook(t, repo)
			downgradeTo(t, pool, 13)
			f.Replay = fingerprint()
			memo := &state.Memo{Request: f.Replay.Request, MemberID: f.member, Status: 409, Body: []byte(start + tc.old + end)}
			testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Memo: memo}))
			testdb.Require(t, store.Migrate(t.Context(), pool, "up"))
			requireReplayJSON(t, read(t, repo, f.Scope).Replay, memo, start+tc.current+end)
			downgradeTo(t, pool, 13)
			requireReplayJSON(t, read(t, repo, f.Scope).Replay, memo, start+tc.rollback+end)
		})
	}
}

func requireReplayJSON(t *testing.T, got, original *state.Memo, expected string) {
	t.Helper()
	if got == nil || got.Status != original.Status || got.MemberID != original.MemberID || got.Request != original.Request || got.GroupID != original.GroupID {
		t.Fatal("migration lost a replay or changed its metadata")
	}
	var body, want core.Data
	testdb.Require(t, core.Decode(got.Body, &body))
	testdb.Require(t, core.Decode([]byte(expected), &want))
	if !reflect.DeepEqual(body, want) {
		t.Fatal("unexpected JSON in migrated replay")
	}
}
