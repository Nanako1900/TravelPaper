package book_test

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// A member name can be unclaimed and assigned again. No new account may
// update a journal or replay a deletion made by a previous holder.
func TestJournalReclaimChecksAuthorBeforeVersionAndKeepsSeparateLineages(t *testing.T) {
	f, _ := trip()
	created := run(t, f, f.Request(), put("雾川", nil), 200)
	first := entries(t, created.Body, date, 1)[0].String("id")
	member := core.Key{Kind: "member", ID: f.Actor.MemberID}
	other := f.Request()
	other.Actor.UserID = core.NewID()
	f.Image.Records[member].Data["_user_id"] = other.Actor.UserID
	for _, val := range []any{"星原", nil, ""} {
		for _, version := range []*int64{nil, new(int64(1)), new(int64(2))} {
			if d := rejects(t, f, other, put(val, version), core.Forbidden, ""); d != nil {
				t.Fatal("returned former author's conflict")
			}
		}
	}
	f.Image.Records[member].Data["_user_id"] = f.Actor.UserID
	cleared := run(t, f, f.Request(), put(nil, new(int64(1))), 200)
	f.Image.Records[member].Data["_user_id"] = other.Actor.UserID
	denied := run(t, f, other, changes.Command{Name: "revertChangeSet", Target: cleared.GroupID}, 200)
	if denied.GroupID != "" || len(f.Delta.Ops) != 0 {
		t.Fatal("new claimant replayed previous author's content")
	}
	second := entries(t, run(t, f, other, put("星原", nil), 200).Body, date, 1)[0]
	version, _ := core.Int64(second["version"])
	if second.String("id") == first || version != 1 || second["body_md"] != "星原" {
		t.Fatal("reused another author's lineage")
	}
	run(t, f, other, put("", new(int64(1))), 200)
	f.Image.Records[member].Data["_user_id"] = f.Actor.UserID
	again := entries(t, run(t, f, f.Request(), put("雾川", nil), 200).Body, date, 1)[0]
	version, _ = core.Int64(again["version"])
	if again["id"] != first || version != 3 {
		t.Fatal("original author lost own version")
	}
}

func TestJournalWritesFailClosedWhenCreationHistoryIsAbsent(t *testing.T) {
	f, _ := trip()
	f.Seed("journal", "", core.Data{"member_id": f.Actor.MemberID, "date": date, "body_md": "雾川"})
	rejects(t, f, f.Request(), put("星原", new(int64(1))), core.Forbidden, "")
}

func TestJournalBatchSeesOwnCreationBeforeCommit(t *testing.T) {
	f, _ := trip()
	create, edit := put("星原", nil), put("雾川", new(int64(1)))
	create.Name, edit.Name = "writeJournal", "writeJournal"
	result, err := f.Engine.ApplyChanges(t.Context(), aiRequest(f), []changes.Command{create, edit}, "")
	if err != nil || result.GroupID == "" || len(f.Delta.Ops) != 2 {
		t.Fatal("batched journal edits", err)
	}
	a, b := f.Delta.Ops[0].After, f.Delta.Ops[1].After
	if a.ID != b.ID || a.Data["body_md"] != "星原" || b.Data["body_md"] != "雾川" || b.Version != 2 {
		t.Fatal("batch lost journal author or version")
	}
}
