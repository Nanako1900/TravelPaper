package changes_test

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func aiFixture() (*testkit.Fixture, changes.Request) {
	f := testkit.New()
	f.Now = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	req := f.Request()
	req.Actor.Via = core.MCP
	req.Actor.AIConnectionID = core.NewID()
	req.Actor.Connection = &core.Connection{Write: true, ClientName: "mock", BookIDs: []string{f.BookID}}
	f.Engine.Register("insert", changes.Policy{}, func(ed *changes.Editor, c changes.Command) (changes.Result, error) {
		r, err := ed.Create("item", c.Target, c.Input, "")
		return changes.Result{Status: 201, Body: ed.Render(r)}, err
	})
	f.Engine.Register("erase", changes.Policy{}, func(ed *changes.Editor, c changes.Command) (changes.Result, error) {
		r, err := ed.Check("item", c.Target, c.Version)
		if err != nil {
			return changes.Result{}, err
		}
		return changes.Result{Status: 204}, ed.Delete(r, c.Version)
	})
	return f, req
}
func addItems(n int) []changes.Command {
	ops := make([]changes.Command, n)
	for i := range ops {
		ops[i] = changes.Command{Name: "insert", Target: core.NewID(), Input: core.Data{"title": "星原"}}
	}
	return ops
}
func heldResult(t *testing.T, r changes.Result) string {
	t.Helper()
	d := core.Object(r.Body)
	if r.Status != 202 || !core.ValidID(r.GroupID) || d.String("status") != "held" || d.String("change_set_id") != r.GroupID || len(d) != 2 {
		t.Fatalf("held response %#v", r)
	}
	return r.GroupID
}
func TestGroupingUsesLastWritePerConnectionAndClosesOnDescription(t *testing.T) {
	f, req := aiFixture()
	save := func(actor changes.Request) string { return success(t, f, actor, addItems(1)[0]).GroupID }
	first := save(req)
	for range 2 {
		f.Now = f.Now.Add(10 * time.Minute)
		if save(req) != first {
			t.Fatal("exactly ten minutes must extend the last group")
		}
	}
	other := req
	other.Actor.AIConnectionID = core.NewID()
	if save(other) == first || save(req) != first {
		t.Fatal("connection isolation")
	}
	f.Now = f.Now.Add(10*time.Minute + time.Microsecond)
	second := save(req)
	if second == first {
		t.Fatal("idle group reopened")
	}
	desc := changes.Command{Name: "describeChange", Input: core.Data{"summary": "雾川"}}
	result := success(t, f, req, desc)
	g := f.Image.Groups[second]
	if result.GroupID != second || g.Summary == nil || *g.Summary != "雾川" || !g.Closed || len(g.Ops) != 1 {
		t.Fatal("description did not close current group")
	}
	_, err := f.Engine.Execute(t.Context(), req, desc)
	_ = expect(t, err, core.RuleViolation, "change_set_not_appendable")
	third := save(req)
	if third == second || len(f.Image.Groups) != 4 || len(f.Image.Snapshots) != 4 {
		t.Fatalf("groups=%d images=%d", len(f.Image.Groups), len(f.Image.Snapshots))
	}
	for _, g := range f.Image.Groups {
		s := f.Image.Snapshots[g.PreSnapshotID]
		if s == nil || s.Kind != "auto_ai" || s.GroupID != g.ID || s.Name != nil || !s.CreatedAt.Equal(g.CreatedAt) || s.Records[g.Ops[0].After.Key].ID != "" {
			t.Fatal("invalid before-image")
		}
	}
	if len(f.Image.Snapshots[f.Image.Groups[first].PreSnapshotID].Records) != 2 || len(f.Image.Snapshots[f.Image.Groups[third].PreSnapshotID].Records) != 8 {
		t.Fatal("before-images drifted")
	}
	req.GroupID = first
	_, err = f.Engine.Execute(t.Context(), req, addItems(1)[0])
	if expect(t, err, core.InvalidRequest, "").Fields[0] != "X-Change-Set" {
		t.Fatal("unexpected header validation")
	}
}
func TestThirtyFirstAndFollowingAreHeldUntilDecision(t *testing.T) {
	f, req := aiFixture()
	ops := addItems(33)
	var applied string
	for i, op := range ops[:30] {
		r := success(t, f, req, op)
		if i == 0 {
			applied = r.GroupID
		}
		if r.GroupID != applied || r.Status != 201 || core.Object(r.Body).String("id") != op.Target {
			t.Fatalf("write %d did not apply", i+1)
		}
	}
	next := heldResult(t, success(t, f, req, ops[30]))
	if heldResult(t, success(t, f, req, ops[31])) != next || next == applied {
		t.Fatal("did not cross into a single held group")
	}
	pending := f.Image.Groups[next]
	if len(pending.Pending) != 2 || pending.Pending[0].Seq != 1 || pending.Pending[1].Seq != 2 || pending.Pending[1].GroupID != next ||
		len(f.Image.Groups[applied].Ops) != 30 || f.Image.Groups[applied].Status != "applied" || len(f.Image.Records) != 32 || len(f.Image.Snapshots) != 2 || len(f.Image.Snapshots[pending.PreSnapshotID].Records) != 32 {
		t.Fatal("mixed applied and held images")
	}
	success(t, f, f.Request(), changes.Command{Name: "confirmChangeSet", Target: next})
	if len(f.Image.Groups[next].Ops) != 2 || len(f.Image.Records) != 34 || !f.Image.Groups[next].Closed {
		t.Fatal("approval did not publish exactly two proposals")
	}
	last := success(t, f, req, ops[32])
	if last.Status != 201 || last.GroupID == next || last.GroupID == applied {
		t.Fatal("approval did not end held state")
	}
}
func TestFifthDeletionAndSwitchKeepTombstonesOutOfLiveState(t *testing.T) {
	f, req := aiFixture()
	for i := 1; i <= 5; i++ {
		r := f.Seed("item", "", core.Data{"title": "雾川"})
		res := success(t, f, req, changes.Command{Name: "erase", Target: r.ID, Version: &r.Version})
		if i <= 4 {
			if res.Status != 204 || f.Image.Records[r.Key].DeletedAt == nil || len(f.Image.Trash) != i {
				t.Fatalf("deletion %d", i)
			}
			continue
		}
		id := heldResult(t, res)
		if f.Image.Records[r.Key].DeletedAt != nil || len(f.Image.Trash) != 4 {
			t.Fatal("fifth created a tombstone")
		}
		success(t, f, f.Request(), changes.Command{Name: "discardChangeSet", Target: id})
		if f.Image.Records[r.Key].DeletedAt != nil || len(f.Image.Trash) != 4 || f.Image.Groups[id].Status != "discarded" {
			t.Fatal("discard changed live state")
		}
	}
	req.Actor.Connection.HoldChanges = true
	second := heldResult(t, success(t, f, req, addItems(1)[0]))
	req.Actor.Connection.HoldChanges = false
	f.Now = f.Now.Add(11 * time.Minute)
	third := heldResult(t, success(t, f, req, addItems(1)[0]))
	if third == second {
		t.Fatal("idle held proposals should form a new group")
	}
	success(t, f, f.Request(), changes.Command{Name: "discardChangeSet", Target: third})
	if heldResult(t, success(t, f, req, addItems(1)[0])) == third {
		t.Fatal("discarded group reopened")
	}
}
func TestAtomicBatchChecksWholeRequestAndRollsBackOnInvalidOperation(t *testing.T) {
	f, req := aiFixture()
	batch := addItems(31)
	original := f.Image
	bad := append(addItems(2), changes.Command{Name: "erase", Target: core.NewID()})
	_, err := f.Engine.ApplyChanges(t.Context(), req, bad, "")
	_ = expect(t, err, core.NotFound, "")
	if op, ok := errors.AsType[*changes.OperationError](err); !ok || op.Index != 2 {
		t.Fatal("expected the third command's original index")
	}
	if original != f.Image || len(f.Image.Records) != 2 || len(f.Image.Snapshots) != 0 {
		t.Fatal("failed batch mutated state")
	}
	r, err := f.Engine.ApplyChanges(t.Context(), req, batch, "示例之旅")
	if err != nil {
		t.Fatal(err)
	}
	id := heldResult(t, r)
	g := f.Image.Groups[id]
	if !g.Closed || len(g.Pending) != 31 || g.Summary == nil || *g.Summary != "示例之旅" || len(f.Image.Records) != 2 || len(f.Delta.Records) != 0 || len(f.Delta.Ops) != 0 {
		t.Fatal("batch partially published")
	}
	success(t, f, f.Request(), changes.Command{Name: "discardChangeSet", Target: id})
	r, err = f.Engine.ApplyChanges(t.Context(), req, batch[:30], "")
	if err != nil || r.Status != 200 || len(f.Image.Groups[r.GroupID].Ops) != 30 || len(f.Image.Records) != 32 {
		t.Fatal("smaller batch not atomic")
	}
	r, err = f.Engine.ApplyChanges(t.Context(), req, addItems(2), "星原")
	if err != nil {
		t.Fatal(err)
	}
	id = heldResult(t, r)
	if len(f.Image.Groups[id].Pending) != 2 || len(f.Image.Records) != 32 {
		t.Fatal("batch did not include earlier group in threshold")
	}
}
func TestAIRejectsInvalidBatchEnvelopeAndDescription(t *testing.T) {
	f, req := aiFixture()
	for _, ops := range [][]changes.Command{nil, addItems(501), {{Name: "unknown"}}, {{Name: "describeChange"}}} {
		_, err := f.Engine.ApplyChanges(t.Context(), req, ops, "")
		if expect(t, err, core.InvalidRequest, "").Fields[0] != "ops" {
			t.Fatal("wrong invalid field")
		}
		op, indexed := errors.AsType[*changes.OperationError](err)
		if indexed != (len(ops) == 1) || indexed && op.Index != 0 {
			t.Fatal("only a failed command has an index, not an invalid batch size")
		}
	}
	for _, summary := range []string{" ", strings.Repeat("团", 501)} {
		_, err := f.Engine.ApplyChanges(t.Context(), req, addItems(1), summary)
		if expect(t, err, core.InvalidRequest, "").Fields[0] != "summary" {
			t.Fatal("batch summary")
		}
		_, err = f.Engine.Execute(t.Context(), req, changes.Command{Name: "describeChange", Input: core.Data{"summary": summary}})
		if expect(t, err, core.InvalidRequest, "").Fields[0] != "summary" {
			t.Fatal("group summary")
		}
	}
	f.Engine.Register("sensitive", changes.Policy{HumanOnly: true}, func(*changes.Editor, changes.Command) (changes.Result, error) {
		t.Fatal("sensitive handler ran")
		return changes.Result{}, nil
	})
	_, err := f.Engine.ApplyChanges(t.Context(), req, []changes.Command{{Name: "sensitive"}}, "")
	_ = expect(t, err, core.HumanOnly, "")
	if op, ok := errors.AsType[*changes.OperationError](err); !ok || op.Index != 0 {
		t.Fatal("missing first operation index for a forbidden command")
	}
	_, err = f.Engine.ApplyChanges(t.Context(), req, []changes.Command{{Name: "confirmChangeSet"}}, "")
	_ = expect(t, err, core.HumanOnly, "")
}
func TestHeldUndoLinksReversalsOnlyAfterApproval(t *testing.T) {
	f, req := aiFixture()
	op := addItems(1)[0]
	first := success(t, f, req, op)
	req.Actor.Connection.HoldChanges = true
	reverse := changes.Command{Name: "revertChangeSet", Target: first.GroupID}
	pending := heldResult(t, success(t, f, req, reverse))
	original := f.Image.Groups[first.GroupID]
	if original.Status != "applied" || len(f.Image.Trash) != 0 || len(f.Image.Reversed) != 0 || f.Image.Records[original.Ops[0].After.Key].DeletedAt != nil || f.Image.Groups[pending].Pending[0].Reverses != original.Ops[0].ID {
		t.Fatal("premature reversal")
	}
	success(t, f, f.Request(), changes.Command{Name: "confirmChangeSet", Target: pending})
	inverse := f.Image.Groups[pending]
	if f.Image.Groups[first.GroupID].Status != "reverted" || len(f.Image.Trash) != 1 || len(inverse.Ops) != 1 || f.Image.Reversed[original.Ops[0].ID] != inverse.Ops[0].ID {
		t.Fatal("missing reversal after approval")
	}
}
func TestLedgerHoldChecksCommittedBookAndFailsClosedOnCalculationError(t *testing.T) {
	f, req := aiFixture()
	r := f.Seed("expense", "", core.Data{"description": "雾川"})
	f.Engine.Register("update", changes.Policy{}, func(ed *changes.Editor, c changes.Command) (changes.Result, error) {
		_, err := ed.Update(r, &r.Version, c.Input)
		return changes.Result{}, err
	})
	cause := fs.ErrInvalid
	f.Engine.CheckSettlement(func(v *changes.View) (bool, error) {
		before, ok := v.Get("expense", r.ID)
		if !ok || before.Data.String("description") != "雾川" {
			t.Fatal("checked mutated book")
		}
		return true, cause
	})
	cmd := changes.Command{Name: "update", Input: core.Data{"description": "星原"}}
	_, err := f.Engine.Execute(t.Context(), req, cmd)
	if !errors.Is(err, cause) || len(f.Image.Groups) > 0 {
		t.Fatal("settlement check failure not atomic")
	}
	cause = nil
	id := heldResult(t, success(t, f, req, cmd))
	if f.Image.Records[r.Key].Data.String("description") != "雾川" || f.Image.Groups[id].Pending[0].After.Data.String("description") != "星原" {
		t.Fatal("settled edit was not held")
	}
}

func TestUndoToolIsBoundToIssuingConnection(t *testing.T) {
	f, req := aiFixture()
	group := success(t, f, req, addItems(1)[0]).GroupID
	own := changes.Command{Name: "undoChange", Target: group}
	other := req
	other.Actor.AIConnectionID = core.NewID()
	_, err := f.Engine.Execute(t.Context(), other, own)
	_ = expect(t, err, core.Forbidden, "")
	if f.Image.Groups[group].Status != "applied" {
		t.Fatal("wrong connection reverted a group")
	}
	result := success(t, f, req, own)
	if result.GroupID == group || f.Image.Groups[group].Status != "reverted" || len(f.Image.Trash) != 1 {
		t.Fatal("missing undo by original connection")
	}
}
