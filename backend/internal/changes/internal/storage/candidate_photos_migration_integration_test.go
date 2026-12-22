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

func TestCandidatePhotoMigrationExtendsOnlyPhotoTargets(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f := newBook(t, repo)
	downgradeTo(t, pool, 14)
	photo := f.photoRecord(f.stage(t, repo))
	photo.Data["target"] = core.Data{"type": "candidate", "id": core.NewID()}
	insert := func(r core.Record) error {
		return write(t, repo, f.Scope, &state.Delta{Records: []core.Record{r}})
	}
	wantConstraint(t, insert(photo), "23514", "tp_attachments_role")
	testdb.Require(t, store.Migrate(t.Context(), pool, "up"))
	for _, patch := range []core.Data{
		{"target": core.Data{"type": "candidate", "id": "雾川"}},
		{"target": core.Data{"type": "other", "id": core.NewID()}},
		{"role": "voucher"}, {"role": "receipt"}, {"role": "inbox"}, {"mime": "application/pdf"},
	} {
		bad := core.Clone(photo)
		for k, v := range patch {
			bad.Data[k] = v
		}
		wantConstraint(t, insert(bad), "23514", "tp_attachments_role")
	}
	testdb.Require(t, insert(photo))
	downgradeTo(t, pool, 15)
	before := read(t, repo, f.Scope)
	wantConstraint(t, store.Migrate(t.Context(), pool, "down"), "23514", "tp_attachments_role")
	if !reflect.DeepEqual(read(t, repo, f.Scope), before) {
		t.Fatal("rejected rollback changed a candidate photo")
	}
}

func TestCandidateMigrationProtectsEveryReplaySource(t *testing.T) {
	for _, source := range []string{"item", "before", "after", "fields", "held", "discarded", "snapshot", "booking", "booking_op", "booking_held", "booking_snapshot", "replay", "replay_fields", "replay_conflict", "unrelated"} {
		t.Run(source, func(t *testing.T) {
			pool := testdb.New(t)
			repo := New(pool)
			f := newBook(t, repo)
			f.History, f.Snapshots = true, true
			a, b := core.NewID(), core.NewID()
			options := []core.Data{{"id": a, "name": "雾川"}, {"id": b, "name": "星原"}}
			item := f.record("item", "", core.Data{"title": "星原", "candidates": options, "chosen_candidate_id": a, "decide_by": "2026-12-01"})
			photo := f.photoRecord(core.NewID())
			photo.Data["target"] = core.Data{"type": "candidate", "id": b}
			d, g := &state.Delta{}, f.group()
			booking := f.record("booking", "", core.Data{"item_id": item.ID, "title": "雾川", "_candidate_id": a})
			switch source {
			case "booking":
				d.Records = []core.Record{booking}
			case "booking_op":
				operation(g, "create", nil, booking)
			case "booking_held":
				operation(g, "create", nil, booking)
				g.Status, g.Via, g.ConnectionID = "held", core.MCP, core.NewID()
				g.Pending, g.Ops = g.Ops, nil
			case "booking_snapshot":
				d.AddSnapshots = []*state.Snapshot{f.snapshot("manual", booking)}
			case "item":
				item.DeletedAt = &f.Now
				d.Records = []core.Record{item}
			case "before":
				after := core.Clone(photo)
				after.Data["target"], after.Version = core.Data{"type": "book", "id": f.BookID}, 2
				operation(g, "update", &photo, after)
			case "after":
				operation(g, "create", nil, item)
			case "fields":
				delete(item.Data, "candidates")
				delete(item.Data, "chosen_candidate_id")
				delete(item.Data, "decide_by")
				operation(g, "create", nil, item)
				g.Ops[0].Fields = []core.Data{{"name": "candidates", "before": options, "after": nil}}
			case "held", "discarded":
				operation(g, "create", nil, item)
				g.Status, g.Via, g.ConnectionID = source, core.MCP, core.NewID()
				g.Pending, g.Ops = g.Ops, nil
			case "snapshot":
				d.AddSnapshots = []*state.Snapshot{f.snapshot("final", photo)}
			case "replay", "replay_fields", "replay_conflict":
				f.Replay = fingerprint()
				status := 201
				reply := item.Public()
				if source == "replay_conflict" {
					status = 409
					reply = core.Data{"error": core.Data{"code": "version_conflict", "message": "version conflict", "details": core.Data{"current": reply}}}
				}
				if source == "replay_fields" {
					op := core.Data{"entity": "attachment", "fields": []core.Data{{"name": "target", "before": nil, "after": photo.Data["target"]}}}
					reply = core.Data{"change_set": core.Data{"ops": []core.Data{op}}}
				}
				body, err := json.Marshal(reply)
				testdb.Require(t, err)
				d.Memo = &state.Memo{Request: f.Replay.Request, Status: status, MemberID: f.member, Body: body}
			case "unrelated":
				page := f.record("page", "", core.Data{"body": item.Data, "title": "雾川"})
				d.Records = []core.Record{page}
				d.AddSnapshots = []*state.Snapshot{f.snapshot("manual", page)}
			}
			if len(g.Ops)+len(g.Pending) > 0 {
				d.Groups, d.Ops = []*state.Group{g}, g.Ops
			}
			testdb.Require(t, write(t, repo, f.Scope, d))
			before := read(t, repo, f.Scope)
			downgradeTo(t, pool, 15)
			err := store.Migrate(t.Context(), pool, "down")
			if source == "unrelated" {
				testdb.Require(t, err)
				countRows(t, pool, "SELECT max(version) FROM tp_schema_migrations", 14)
				testdb.Require(t, store.Migrate(t.Context(), pool, "up"))
			} else {
				wantConstraint(t, err, "23514", "tp_candidates_rollback")
				countRows(t, pool, "SELECT max(version) FROM tp_schema_migrations", 15)
			}
			if !reflect.DeepEqual(before, read(t, repo, f.Scope)) {
				t.Fatal("candidate rollback guard changed data")
			}
		})
	}
}
