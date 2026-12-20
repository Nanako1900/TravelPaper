package web

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
)

func TestAttentionHeldUsesAccountAndMemberAndExcludesDeletedBooks(t *testing.T) {
	f := testkit.New()
	own := f.Seed("item", "", core.Data{"title": "雾川"})
	id := f.Propose(own, "title", "星原")
	other := f.Propose(own, "title", "雾川")
	f.Image.Groups[other].UserID = core.NewID()
	oldName := f.Propose(own, "title", "星原")
	f.Image.Groups[oldName].MemberID = core.NewID()
	a := API{Engine: f.Engine, Resolve: func(*http.Request) (session.Principal, error) { return session.Principal{Actor: f.Actor}, nil }}
	call := func() []core.Data {
		r := httptest.NewRequestWithContext(t.Context(), "GET", "/api/v1/me/attention", nil)
		result, err := a.attention(r)
		rows, ok := core.Object(result.Body)["items"].([]core.Data)
		if err != nil || !ok {
			t.Fatalf("attention %v", err)
		}
		return rows
	}
	rows := call()
	if len(rows) != 1 || rows[0].String("kind") != "held_change_set" || core.Object(rows[0]["target"]).String("id") != id || rows[0]["subject"] != nil {
		t.Fatal("wrong decision list")
	}
	k := core.Key{Kind: "book", ID: f.BookID}
	b := f.Image.Records[k]
	b.DeletedAt = &b.UpdatedAt
	f.Image.Records[k] = b
	if len(call()) != 0 {
		t.Fatal("deleted book still emits reminders")
	}
}
