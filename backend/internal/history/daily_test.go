package history_test

import (
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/history"
)

func TestDailySnapshotHasNoCreatorEvenForOlderRows(t *testing.T) {
	f := setup()
	f.item(t, first, "示例之旅")
	daily := f.Delta.AddSnapshots[0]
	if daily.Kind != "auto_daily" || daily.MemberID != "" {
		t.Error("daily save attributed to a member")
	}
	// Older rows have the member who happened to write first that day.
	daily.MemberID = f.Actor.MemberID
	for _, actor := range []core.Actor{f.Actor, f.peer.Actor} {
		f.read(t, actor, func(v *changes.View) {
			page, err := history.List(v, "", 1)
			items := array(t, page, "items")
			if err != nil || len(items) != 1 || items[0]["id"] != daily.ID {
				t.Fatalf("shared daily save missing: %v, %v", page, err)
			}
			if creator, ok := items[0]["created_by_member_id"]; !ok || creator != nil {
				t.Errorf("legacy daily creator = %v, want explicit null", creator)
			}
		})
	}
}

func TestPrivateDailySnapshotHiddenBeforePagingAndDirectLookup(t *testing.T) {
	f := setup()
	f.run(t, f.Request(), personal(123))
	daily := f.Delta.AddSnapshots[0]
	f.read(t, f.Actor, func(v *changes.View) {
		page, err := history.List(v, "", 1)
		items := array(t, page, "items")
		if err != nil || len(items) != 1 || items[0]["id"] != daily.ID || items[0]["diff_to_now"] != 1 {
			t.Fatalf("owner lost private history: %v, %v", page, err)
		}
	})
	f.read(t, f.peer.Actor, func(v *changes.View) {
		page, err := history.List(v, "", 1)
		if err != nil || len(array(t, page, "items")) != 0 || page["next_cursor"] != nil {
			t.Errorf("peer can infer a personal write: %v, %v", page, err)
		}
		page, err = history.List(v, daily.ID, 1)
		expectMissing(t, page, err)
		out, err := history.Compare(v, daily.ID, "", false)
		expectMissing(t, out, err)
	})
	f.reject(t, f.peer, changes.Command{Name: "setFinalSnapshot", Target: daily.ID, Input: core.Data{"name": "示例之旅"}}, core.NotFound, "")
	f.reject(t, f.peer, changes.Command{Name: "restoreSnapshot", Target: daily.ID}, core.NotFound, "")
	// A private write must not consume the shared safety copy for this date.
	f.item(t, first, "示例之旅")
	f.read(t, f.peer.Actor, func(v *changes.View) {
		page, err := history.List(v, "", 1)
		items := array(t, page, "items")
		if err != nil || len(items) != 1 || items[0]["id"] == daily.ID || items[0]["diff_to_now"] != 1 || page["next_cursor"] != nil {
			t.Fatalf("expected one independent shared daily save: %v, %v", page, err)
		}
	})
}

func TestDailyComparisonHidesOldPersonalRowsAndChanges(t *testing.T) {
	f := setup()
	expense := id(f.run(t, f.Request(), personal(100)))
	f.Now = f.Now.Add(24 * time.Hour)
	f.item(t, first, "示例之旅")
	daily := f.Delta.AddSnapshots[0].ID
	f.run(t, f.Request(), changes.Command{Name: "patchExpense", Target: expense, Version: number(1), Input: core.Data{"amount": money(150, "CNY")}})
	for _, tc := range []struct {
		actor core.Actor
		count int
	}{{f.Actor, 2}, {f.peer.Actor, 1}} {
		report := f.diff(t, tc.actor, daily, "", false)
		if core.Object(report["summary"])["total"] != tc.count || len(array(t, report, "sections")) != tc.count {
			t.Fatalf("incorrect visible difference count for %d changes", tc.count)
		}
	}
}

func TestFirstSharedWriteAfterPrivateAIOrLegacySaveStillHasDailyImage(t *testing.T) {
	for _, kind := range []string{"private AI", "private legacy"} {
		t.Run(kind, func(t *testing.T) {
			f := setup()
			if kind == "private AI" {
				f.run(t, f.ai, personal(120))
			} else {
				f.run(t, f.Request(), personal(120))
				old := f.Delta.AddSnapshots[0]
				old.MemberID, old.PrivateTo = f.Actor.MemberID, ""
			}
			f.run(t, f.peer, changes.Command{Name: "patchDay", Target: first, Version: number(0), Input: core.Data{"city": "雾川"}})
			f.read(t, f.peer.Actor, func(v *changes.View) {
				page, err := history.List(v, "", 1)
				items := array(t, page, "items")
				if err != nil || len(items) != 1 || items[0]["kind"] != "auto_daily" || items[0]["diff_to_now"] != 1 || items[0]["created_by_member_id"] != nil || page["next_cursor"] != nil {
					t.Fatal("a peer's earlier personal save hid today's shared before-image")
				}
			})
		})
	}
}

func TestLegacyDailyWithoutMatchingTriggerDoesNotRevealPrivateActivity(t *testing.T) {
	f := setup()
	f.run(t, f.Request(), personal(120))
	old := f.Delta.AddSnapshots[0]
	old.MemberID, old.PrivateTo = f.Actor.MemberID, ""
	// A history row from another instant cannot prove that this one was shared.
	old.CreatedAt = old.CreatedAt.Add(-time.Second)
	f.read(t, f.peer.Actor, func(v *changes.View) {
		page, err := history.List(v, "", 1)
		if err != nil || len(array(t, page, "items")) != 0 || page["next_cursor"] != nil {
			t.Fatal("orphaned daily metadata exposed an unverified personal edit")
		}
		report, err := history.Compare(v, old.ID, "", false)
		expectMissing(t, report, err)
	})
}
