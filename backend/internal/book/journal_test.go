package book

import (
	"errors"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestReplayNewJournalOnlyForActingMember(t *testing.T) {
	f := testkit.New()
	f.Seed("book", f.BookID, core.Data{"title": "示例之旅", "start_date": "2026-12-01", "end_date": "2026-12-03"})
	peer := f.Seed("member", "", core.Data{"name": "小禾", "_user_id": core.NewID(), "status": "active"})
	if err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		rec := core.Record{Key: core.Key{Kind: "journal", ID: core.NewID()}, BookID: f.BookID, Data: core.Data{"date": "2026-12-02", "body_md": "星原", "member_id": v.Actor.MemberID}}
		if err := guardJournal(v, nil, rec); err != nil {
			t.Fatalf("own journal %v", err)
		}
		rec.Data["member_id"] = peer.ID
		p, ok := errors.AsType[*core.Error](guardJournal(v, nil, rec))
		if !ok || p.Code != core.Forbidden {
			t.Fatal("replay admitted a journal by someone else")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
