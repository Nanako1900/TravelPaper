package web

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
)

func TestDecisionAttentionUsesLocalCalendarUntilItemDayEnds(t *testing.T) {
	for _, tc := range []struct {
		name, deadline string
		want           bool
	}{
		{"overdue", "2026-12-01", true}, {"local today", "2026-12-31", true},
		{"three calendar days", "2027-01-03", true}, {"four calendar days", "2027-01-04", false},
		{"item today", "2026-12-01", true}, {"item yesterday", "2026-12-01", false},
		{"no deadline", "", false}, {"selected", "2026-12-31", false}, {"ordinary", "2026-12-31", false},
		{"archived", "2026-12-31", false}, {"deleted", "2026-12-31", false}, {"private", "2026-12-31", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := testkit.New()
			f.Seed("book", f.BookID, core.Data{"timezone": "Asia/Tokyo", "end_date": "2027-01-05", "archived": tc.name == "archived"})
			choice := core.NewID()
			slot := f.Seed("item", "", core.Data{"title": "雾川的午饭", "date": "2027-01-05", "decide_by": tc.deadline,
				"candidates": []any{core.Data{"id": choice}, core.Data{"id": core.NewID()}}, "chosen_candidate_id": nil})
			switch tc.name {
			case "item today":
				slot.Data["date"] = "2026-12-31"
			case "item yesterday":
				slot.Data["date"] = "2026-12-30"
			case "selected":
				slot.Data["chosen_candidate_id"] = choice
			case "ordinary":
				delete(slot.Data, "candidates")
			case "deleted":
				slot.DeletedAt = &slot.UpdatedAt
			case "private":
				slot.PrivateTo = f.Actor.UserID
			case "no deadline":
				slot.Data["decide_by"] = nil
			}
			f.Image.Records[slot.Key] = slot
			if err := f.Engine.ReadHistory(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
				v.Now = time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
				rows, err := attentionFor(v)
				want := []core.Data{alert(v, "decision_due", "item", slot.ID, "雾川的午饭", tc.deadline, nil)}
				if tc.want && !reflect.DeepEqual(rows, want) || !tc.want && len(rows) != 0 {
					t.Fatalf("unexpected decision reminders: %v", rows)
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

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
	b.Data["archived"] = true
	f.Image.Records[k] = b
	if len(call()) != 0 {
		t.Fatal("archived book still emits reminders")
	}
	b.Data["archived"] = false
	b.DeletedAt = &b.UpdatedAt
	f.Image.Records[k] = b
	if len(call()) != 0 {
		t.Fatal("deleted book still emits reminders")
	}
}
