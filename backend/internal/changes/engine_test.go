package changes_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"reflect"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

func expect(t *testing.T, err error, code core.Code, rule string) *core.Error {
	t.Helper()
	e, ok := errors.AsType[*core.Error](err)
	if !ok || e.Code != code || e.Rule != rule {
		t.Fatalf("want %s %s, got %#v (%v)", code, rule, e, err)
	}
	return e
}

func value(t *testing.T, v any) int64 {
	t.Helper()
	n, ok := core.Int64(v)
	if !ok {
		t.Fatalf("expected integer, got %T", v)
	}
	return n
}

func editItem(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	current, err := ed.Check("item", c.Target, c.Version)
	if err != nil {
		return changes.Result{}, err
	}
	current.PrivateTo = "forged"
	current.Version = 66
	n, err := ed.Move(current, c.Version, c.Input)
	return changes.Result{Status: 200, Body: ed.Render(n)}, err
}

func moving(f *testkit.Fixture) (core.Record, changes.Command) {
	f.Engine.Register("move", changes.Policy{}, editItem)
	r := f.Seed("item", "", core.Data{"date": "2026-12-01", "sort": "a", "title": "雾川", "_hidden": "internal"})
	return r, changes.Command{Name: "move", Version: &r.Version, Target: r.ID, Input: core.Data{"date": "2026-12-02", "sort": "b", "title": "雾川", "_hidden": "private"}}
}

func TestMoveStoresActualImagesAndFields(t *testing.T) {
	f := testkit.New()
	r, c := moving(f)
	req := f.Request()
	req.Actor.MemberID = core.NewID()
	result, err := f.Engine.Execute(t.Context(), req, c)
	if err != nil {
		t.Fatal(err)
	}
	g := f.Image.Groups[result.GroupID]
	if g == nil || g.ID == "" || g.Summary != nil || g.Status != "applied" || g.UserID != f.Actor.UserID || g.Via != core.Web || g.MemberID != f.Actor.MemberID || len(g.Ops) != 1 {
		t.Fatalf("group %+v", g)
	}
	if !f.Last.Write || f.Last.UserID != req.Actor.UserID || f.Last.BookID != r.BookID || len(f.Delta.Groups) != 1 || len(f.Delta.Ops) != 1 || len(f.Delta.Records) != 1 {
		t.Fatalf("transaction %+v %+v", f.Last, f.Delta)
	}
	op := g.Ops[0]
	if op.Action != "move" || op.Seq != 1 || !core.ValidID(op.ID) || op.GroupID != g.ID || !reflect.DeepEqual(*op.Before, r) {
		t.Fatalf("invalid operation %+v", op)
	}
	want := []core.Data{{"name": "date", "before": "2026-12-01", "after": "2026-12-02"}, {"name": "sort", "before": "a", "after": "b"}}
	if !reflect.DeepEqual(op.Fields, want) {
		t.Fatalf("changed fields = %#v", op.Fields)
	}
	c.Input["sort"] = "tampered"
	core.Object(result.Body)["sort"] = "tampered"
	after := f.Image.Records[r.Key]
	if after.PrivateTo != "" || after.By != f.Actor.MemberID || after.Version != 2 || !after.CreatedAt.Equal(r.CreatedAt) || !after.UpdatedAt.Equal(g.UpdatedAt) || after.Data.String("sort") != "b" || after.Data.String("date") != "2026-12-02" || !reflect.DeepEqual(op.After, after) {
		t.Fatalf("invalid after: %+v", after)
	}
	if _, leak := core.Object(result.Body)["_hidden"]; leak {
		t.Fatal("private field exposed")
	}
}

func TestChecksPrecedeCallbackAndHideForeignRecords(t *testing.T) {
	f := testkit.New()
	private := f.Seed("item", "", core.Data{"title": "星原"})
	private.PrivateTo = core.NewID()
	f.Image.Records[private.Key] = private
	cross := f.Seed("item", "", core.Data{})
	cross.BookID = core.NewID()
	f.Image.Records[cross.Key] = cross
	removed := f.Seed("item", "", core.Data{})
	now := time.Now()
	removed.DeletedAt = &now
	f.Image.Records[removed.Key] = removed
	visible, c := moving(f)
	err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		list := v.List("item")
		if len(list) != 1 || list[0].ID != visible.ID || v.Render(private) != nil || v.Render(cross) != nil {
			t.Fatalf("visibility: %+v", list)
		}
		list[0].Data["sort"] = "tampered"
		if again, ok := v.Get("item", visible.ID); !ok || again.Data.String("sort") != "a" {
			t.Fatal("read exposed mutable record")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []core.Record{private, cross, removed} {
		cmd := c
		cmd.Target = r.ID
		cmd.Version = nil
		_, err = f.Engine.Execute(t.Context(), f.Request(), cmd)
		_ = expect(t, err, core.NotFound, "")
	}
	for _, bad := range []struct {
		actor core.Actor
		book  string
		want  core.Code
	}{
		{core.Actor{}, f.BookID, core.Unauthenticated}, {core.Actor{UserID: core.NewID(), MemberID: f.Actor.MemberID, Via: core.Web}, f.BookID, core.NotFound}, {f.Actor, core.NewID(), core.NotFound}, {f.Actor, "bad", core.NotFound},
	} {
		err = f.Engine.Read(t.Context(), bad.actor, bad.book, func(*changes.View) error { t.Fatal("unauthorized callback"); return nil })
		_ = expect(t, err, bad.want, "")
		_, err = f.Engine.Execute(t.Context(), changes.Request{Actor: bad.actor, BookID: bad.book}, c)
		_ = expect(t, err, bad.want, "")
	}
}

func TestMissingVersionConflictAndProjectedCurrent(t *testing.T) {
	f := testkit.New()
	r, c := moving(f)
	f.Engine.Project("item", func(_ *changes.View, r core.Record) core.Data {
		return core.Data{"version": r.Version, "sort": r.Data.String("sort"), "updated_by_member_id": r.By}
	})
	c.Version = nil
	_, err := f.Engine.Execute(t.Context(), f.Request(), c)
	if e := expect(t, err, core.InvalidRequest, ""); !reflect.DeepEqual(e.Fields, []string{"If-Match"}) {
		t.Fatal(e.Fields)
	}
	zero := int64(0)
	c.Version = &zero
	_, err = f.Engine.Execute(t.Context(), f.Request(), c)
	e := expect(t, err, core.VersionConflict, "")
	if !reflect.DeepEqual(e.Current, core.Data{"version": r.Version, "sort": "a", "updated_by_member_id": f.Actor.MemberID}) || f.Delta != nil {
		t.Fatalf("current %+v", e.Current)
	}
}

func TestAtomicCreateUpdateDeleteAndCommitFailure(t *testing.T) {
	f := testkit.New()
	fail := true
	f.Engine.Register("sequence", changes.Policy{}, func(ed *changes.Editor, _ changes.Command) (changes.Result, error) {
		r, err := ed.Create("booking", "", core.Data{"title": "雾川"}, "")
		if err != nil {
			return changes.Result{}, err
		}
		r, err = ed.Update(r, &r.Version, core.Data{"title": "星原"})
		if err != nil {
			return changes.Result{}, err
		}
		if err = ed.Delete(r, &r.Version); err != nil {
			return changes.Result{}, err
		}
		if fail {
			return changes.Result{}, fs.ErrInvalid
		}
		return changes.Result{Status: 204}, nil
	})
	for _, cause := range []error{fs.ErrInvalid, fs.ErrPermission} {
		if !fail {
			f.Failure = cause
		}
		res, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "sequence"})
		if !errors.Is(err, cause) || res.GroupID != "" || res.Status != 0 || len(f.Image.Records) != 2 || len(f.Image.Groups) != 0 || len(f.Image.Trash) != 0 {
			t.Fatalf("rollback %+v %v", res, err)
		}
		if st, ok := errors.AsType[*diagnostic.StepError](err); !ok || st.Module != "changes" || st.Step != "write book" {
			t.Fatalf("missing error context: %v", err)
		}
		fail = false
	}
	f.Failure = nil
	res, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "sequence"})
	if err != nil || res.Status != 204 || len(f.Delta.Records) != 3 || len(f.Delta.Ops) != 3 || len(f.Delta.AddTrash) != 1 {
		t.Fatalf("atomic write %+v %v", res, err)
	}
	for i, action := range []string{"create", "update", "delete"} {
		op := f.Delta.Ops[i]
		if op.Action != action || op.GroupID != res.GroupID || op.Seq != i+1 || op.After.Version != int64(i+1) || (op.Before == nil) != (i == 0) {
			t.Fatalf("op %d: %+v", i, op)
		}
	}
	trash := f.Delta.AddTrash[0]
	if trash.ID == trash.Key.ID || trash.MemberID != f.Actor.MemberID || trash.Version != 3 || trash.ExpiresAt.Sub(trash.DeletedAt) != 30*24*time.Hour || f.Image.Records[trash.Key].DeletedAt == nil {
		t.Fatal("incorrect trash record")
	}
}

func TestRequiredIdempotencyRejectsMissingKeyBeforeEdit(t *testing.T) {
	f := testkit.New()
	r, c := moving(f)
	c.Name = "keyed"
	f.Engine.Register(c.Name, changes.Policy{HumanOnly: true, RequireIdempotency: true}, editItem)
	req := f.Request()
	_, err := f.Engine.Execute(t.Context(), req, c)
	problem := expect(t, err, core.InvalidRequest, "")
	if !reflect.DeepEqual(problem.Fields, []string{"Idempotency-Key"}) || len(f.Image.Groups) != 0 || f.Image.Records[r.Key].Version != 1 {
		t.Fatal("unkeyed edit changed state or did not identify the required header")
	}
	req.IdempotencyKey = "sample"
	if _, err = f.Engine.Execute(t.Context(), req, c); err != nil || f.Image.Records[r.Key].Version != 2 {
		t.Fatalf("keyed edit not applied: %v", err)
	}
}

func TestIdempotentReplayIncludesGroupAndAuthorization(t *testing.T) {
	f := testkit.New()
	r, c := moving(f)
	req := f.Request()
	req.IdempotencyKey = "test-post"
	got, err := f.Engine.Execute(t.Context(), req, c)
	if err != nil {
		t.Fatal(err)
	}
	retry, err := f.Engine.Execute(t.Context(), req, c)
	if err != nil || retry.Status != 200 || got.GroupID == "" || retry.GroupID != got.GroupID || value(t, core.Object(retry.Body)["version"]) != 2 || len(f.Image.Groups) != 1 || f.Image.Records[r.Key].Version != 2 {
		t.Fatalf("replay %+v %v", retry, err)
	}
	changed := c
	changed.Input = core.Data{"new": json.Number("1")}
	_, err = f.Engine.Execute(t.Context(), req, changed)
	_ = expect(t, err, core.RuleViolation, "idempotency_key_reused")
	f.Image.Records[core.Key{Kind: "member", ID: f.Actor.MemberID}].Data["status"] = "removed"
	_, err = f.Engine.Execute(t.Context(), req, c)
	_ = expect(t, err, core.NotFound, "")
}

func TestAppendChecksGroupOwnerBookTransportAndStatus(t *testing.T) {
	f := testkit.New()
	_, c := moving(f)
	req := f.Request()
	result, err := f.Engine.Execute(t.Context(), req, c)
	if err != nil {
		t.Fatal(err)
	}
	req.GroupID = result.GroupID
	version := int64(2)
	c.Version = &version
	c.Input = core.Data{"sort": "c"}
	res, err := f.Engine.Execute(t.Context(), req, c)
	g := f.Image.Groups[result.GroupID]
	if err != nil || res.GroupID != result.GroupID || len(g.Ops) != 2 || g.Ops[1].Seq != 2 || !f.Last.History || len(f.Delta.Ops) != 1 {
		t.Fatalf("append: %+v %v", res, err)
	}
	for _, field := range []*string{&g.UserID, &g.MemberID, &g.ConnectionID} {
		original := *field
		*field = core.NewID()
		_, err = f.Engine.Execute(t.Context(), req, c)
		_ = expect(t, err, core.Forbidden, "")
		*field = original
	}
	g.Via = core.MCP
	_, err = f.Engine.Execute(t.Context(), req, c)
	_ = expect(t, err, core.Forbidden, "")
	g.Via = core.Web
	g.BookID = core.NewID()
	_, err = f.Engine.Execute(t.Context(), req, c)
	_ = expect(t, err, core.NotFound, "")
	g.BookID = f.BookID
	for _, s := range []string{"held", "discarded", "reverted", "partially_reverted"} {
		g.Status = s
		if s == "held" || s == "discarded" {
			g.Pending = g.Ops
		} else {
			g.Pending = nil
		}
		_, err = f.Engine.Execute(t.Context(), req, c)
		_ = expect(t, err, core.RuleViolation, "change_set_not_appendable")
	}
}
