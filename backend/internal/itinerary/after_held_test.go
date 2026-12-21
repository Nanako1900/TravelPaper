package itinerary

import (
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/bookings"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/legs"
)

func proposeAfter(t *testing.T, f *testkit.Fixture, cmd changes.Command) string {
	t.Helper()
	held, err := f.Engine.Execute(t.Context(), orderRequest(f, true), cmd)
	if err != nil || held.Status != 202 {
		t.Fatal("insertion not held", err)
	}
	equalJSON(t, held.Body, core.Data{"status": "held", "change_set_id": held.GroupID})
	return held.GroupID
}

func TestHeldCreateAfterSupportsFirstAndSameBatchAnchorAtApproval(t *testing.T) {
	f := fixture()
	early := at(t, f, first, "08:00")
	start := afterInput(nil)
	next := afterInput(start.ReservedID)
	held, err := f.Engine.ApplyChanges(t.Context(), orderRequest(f, true), []changes.Command{start, next}, "")
	if err != nil || held.Status != 202 {
		t.Fatal("propose pair", err)
	}
	expectOrder(t, f, first, early)
	proposals := f.Image.Groups[held.GroupID].Pending
	if len(proposals) != 2 {
		t.Fatal("expected exactly the two proposed creations")
	}
	for i, want := range []string{"", start.ReservedID} {
		op := proposals[i]
		if op.InsertAfter == nil || *op.InsertAfter != want {
			t.Fatal("pending insertion intent missing")
		}
		if _, ok := op.After.Data["after"]; ok {
			t.Fatal("stored command-only parameter in the proposed document")
		}
	}
	peer := at(t, f, first, "07:00")
	confirmed := run(t, f, changes.Command{Name: "confirmChangeSet", Target: held.GroupID})
	if core.Object(confirmed.Body)["skipped"] != nil {
		t.Fatal("eligible insertion skipped")
	}
	expectOrder(t, f, first, start.ReservedID, next.ReservedID, peer, early)
	for _, op := range f.Image.Groups[held.GroupID].Ops {
		if op.InsertAfter != nil || op.After.Version != 1 {
			t.Fatal("temporary proposal metadata or version leaked into applied operations")
		}
	}
	revert(t, f, held.GroupID, "reverted", "reverted")
	expectOrder(t, f, first, peer, early)
}

func TestHeldCreateAfterFollowsCurrentAnchorInsteadOfOldGapOrTime(t *testing.T) {
	f := fixture()
	a, b, c := at(t, f, first, "08:00"), at(t, f, first, "12:00"), at(t, f, first, "18:00")
	add := afterInput(a)
	group := proposeAfter(t, f, add)
	run(t, f, command("moveItem", a, 1, core.Data{"date": first, "after_item_id": b}))
	expectOrder(t, f, first, b, a, c)
	confirmed := run(t, f, changes.Command{Name: "confirmChangeSet", Target: group})
	if core.Object(confirmed.Body)["skipped"] != nil {
		t.Fatal("same-day anchor did not survive a move")
	}
	expectOrder(t, f, first, b, a, add.ReservedID, c)
}

func TestHeldCreateAfterMissingAnchorOrConcurrentLegSkipsBookingAndInsertionTogether(t *testing.T) {
	for _, scenario := range []string{"deleted", "different day", "new leg", "updated leg"} {
		t.Run(scenario, func(t *testing.T) {
			f := fixture()
			bookings.Register(f.Engine)
			legs.Register(f.Engine)
			a, b := at(t, f, first, "08:00"), at(t, f, first, "18:00")
			var route core.Record
			if scenario == "updated leg" {
				route = afterRoute(t, f, a, b)
			}
			add := afterInput(a)
			add.Input["needs_booking"] = true
			group := proposeAfter(t, f, add)
			expected := []string{a, b}
			switch scenario {
			case "deleted":
				run(t, f, command("deleteItem", a, 1, nil))
				expected = []string{b}
			case "different day":
				run(t, f, command("moveItem", a, 1, core.Data{"date": second}))
				expected = []string{b}
			case "new leg":
				route = afterRoute(t, f, a, b)
			case "updated leg":
				run(t, f, command("patchLeg", route.ID, 1, core.Data{"note": "星原"}))
				route = f.Image.Records[route.Key]
			}
			pending := f.Image.Groups[group].Pending
			if len(pending) < 2 {
				t.Fatal("booking not part of held command")
			}
			confirmed := run(t, f, changes.Command{Name: "confirmChangeSet", Target: group})
			result := core.Object(confirmed.Body)
			outcomes, ok := result["skipped"].([]core.Data)
			if !ok || len(outcomes) != len(pending) || result["status"] != "discarded" {
				t.Fatal("partial insertion at a stale location")
			}
			for i, outcome := range outcomes {
				equalJSON(t, outcome, core.Data{"op_id": pending[i].ID, "outcome": "skipped", "reason": "changed_since"})
			}
			expectOrder(t, f, first, expected...)
			if route.ID != "" && !reflect.DeepEqual(f.Image.Records[route.Key], route) {
				t.Fatal("approval damaged a concurrent leg")
			}
			read(t, f, func(v *changes.View) {
				if len(v.List("booking")) != 0 {
					t.Fatal("left a reservation after skipping its item")
				}
			})
		})
	}
}

func TestHeldCreateAfterMayRemoveOriginalLegDespiteConflictingClock(t *testing.T) {
	f := fixture()
	legs.Register(f.Engine)
	a, b := at(t, f, first, "08:00"), at(t, f, first, "18:00")
	route := afterRoute(t, f, a, b)
	add := afterInput(a)
	group := proposeAfter(t, f, add)
	run(t, f, command("patchItem", b, 1, core.Data{"time": core.Data{"start": "10:00"}}))
	confirmed := run(t, f, changes.Command{Name: "confirmChangeSet", Target: group})
	if core.Object(confirmed.Body)["skipped"] != nil || f.Image.Records[route.Key].DeletedAt == nil {
		t.Fatal("wrong gap at approval")
	}
	expectOrder(t, f, first, a, add.ReservedID, b)
	revert(t, f, group, "reverted", "reverted")
	expectOrder(t, f, first, a, b)
	if f.Image.Records[route.Key].DeletedAt != nil {
		t.Fatal("route not restored")
	}
}

func TestCreateAfterKeepsIntentWhenWholeBatchCrossesApprovalThreshold(t *testing.T) {
	f := fixture()
	a, b := at(t, f, first, "08:00"), at(t, f, first, "18:00")
	cmd := afterInput(a)
	batch := []changes.Command{cmd}
	for range 30 {
		batch = append(batch, createInput(core.Data{"date": second}))
	}
	proposed, err := f.Engine.ApplyChanges(t.Context(), orderRequest(f, false), batch, "")
	if err != nil || proposed.Status != 202 {
		t.Fatalf("expected threshold approval, got %d %v", proposed.Status, err)
	}
	expectOrder(t, f, first, a, b)
	expectOrder(t, f, second)
	peer := at(t, f, first, "12:00")
	result := run(t, f, changes.Command{Name: "confirmChangeSet", Target: proposed.GroupID})
	if core.Object(result.Body)["skipped"] != nil {
		t.Fatal("unexpected skip")
	}
	expectOrder(t, f, first, a, cmd.ReservedID, peer, b)
	if len(f.Image.Groups[proposed.GroupID].Ops) != len(batch) {
		t.Fatal("incomplete batch")
	}
}
