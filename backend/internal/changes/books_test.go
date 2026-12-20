package changes_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// The digest lookup raced a rotation. Only the transaction can tell.
type staleInvite struct{ *testkit.Fixture }

func (s staleInvite) InviteBook(context.Context, string) (string, error) { return s.BookID, nil }

func TestInviteIsRecheckedBeforeCoverAndClaim(t *testing.T) {
	f := testkit.New()
	f.Seed("invite", "", core.Data{"enabled": true, "_digest": "new", "_invited_by_member_id": f.Actor.MemberID})
	e := changes.NewWithRepository(staleInvite{f})
	e.Register("accept", changes.Policy{Join: true, HumanOnly: true}, func(*changes.Editor, changes.Command) (changes.Result, error) {
		t.Fatal("stale link reached command")
		return changes.Result{}, nil
	})
	_, err := e.InviteCover(t.Context(), "old", f.Actor)
	_ = expect(t, err, core.NotFound, "")
	_, err = e.Execute(t.Context(), changes.Request{Actor: f.Actor}, changes.Command{Name: "accept", Target: "old"})
	_ = expect(t, err, core.NotFound, "")
	cover, err := e.InviteCover(t.Context(), "new", core.Actor{})
	if err != nil || cover.MyBookID != "" || cover.Title != "示例之旅" || len(cover.Names) != 1 || cover.Names[0].ID != "" || cover.InvitedBy != "阿树" {
		t.Fatalf("anonymous %+v, %v", cover, err)
	}
	cover, err = e.InviteCover(t.Context(), "new", f.Actor)
	if err != nil || cover.MyBookID != f.BookID {
		t.Fatalf("member %+v, %v", cover, err)
	}
}

func TestBookCreationReplayChecksOriginalMembership(t *testing.T) {
	f := testkit.New()
	f.Engine.Register("create", changes.Policy{CreateBook: true}, func(ed *changes.Editor, _ changes.Command) (changes.Result, error) {
		b, err := ed.Create("book", ed.BookID, core.Data{"title": "示例之旅"}, "")
		if err != nil {
			return changes.Result{}, err
		}
		_, err = ed.Create("member", ed.Actor.MemberID, core.Data{"_user_id": ed.Actor.UserID, "status": "active"}, "")
		return changes.Result{Body: b.Public()}, err
	})
	req := changes.Request{Actor: f.Actor, IdempotencyKey: "sample"}
	c := changes.Command{Name: "create"}
	first := success(t, f, req, c)
	again := success(t, f, req, c)
	if first.GroupID != again.GroupID || core.Object(first.Body).String("book_id") != core.Object(again.Body).String("book_id") {
		t.Fatalf("retry returned a different book: %+v", again)
	}
	target := f.Image.Groups[first.GroupID].MemberID
	m := f.Image.Records[core.Key{Kind: "member", ID: target}]
	m.Data["status"] = "left"
	got, err := f.Engine.Execute(t.Context(), req, c)
	_ = expect(t, err, core.NotFound, "")
	if got.Body != nil {
		t.Fatal("replayed inaccessible book")
	}
}

func TestBookLibraryHidesExpiredAndOutOfScope(t *testing.T) {
	f := testkit.New()
	run := func(a core.Actor, want int) {
		t.Helper()
		seen := 0
		err := f.Engine.Books(t.Context(), a, false, func(v *changes.View) error {
			seen++
			if v.Book().ID != f.BookID || v.Actor.MemberID != f.Actor.MemberID {
				t.Fatalf("wrong scope %+v", v.Actor)
			}
			return nil
		})
		if err != nil || seen != want {
			t.Fatalf("books %d want %d, %v", seen, want, err)
		}
	}
	a := core.Actor{UserID: f.Actor.UserID, Via: core.MCP, Connection: &core.Connection{}, AIConnectionID: core.NewID()}
	run(a, 0)
	a.Connection.BookIDs = []string{f.BookID}
	run(a, 1)
	key := core.Key{Kind: "book", ID: f.BookID}
	b := f.Image.Records[key]
	at := time.Now().Add(-6 * 24 * time.Hour)
	b.DeletedAt = &at
	f.Image.Records[key] = b
	run(f.Actor, 1)
	at = at.Add(-24 * time.Hour)
	run(f.Actor, 0)
}
func TestJoiningRequiresACommittedBinding(t *testing.T) {
	f := testkit.New()
	f.Seed("invite", "", core.Data{"enabled": true, "_digest": "new", "_invited_by_member_id": f.Actor.MemberID})
	f.Engine.Register("accept", changes.Policy{Join: true, HumanOnly: true}, func(ed *changes.Editor, _ changes.Command) (changes.Result, error) {
		_, err := ed.Create("member", ed.Actor.MemberID, core.Data{"status": "active"}, "")
		return changes.Result{}, err
	})
	orig := f.Image
	got, err := f.Engine.Execute(t.Context(), changes.Request{Actor: core.Actor{Via: core.Web, UserID: core.NewID()}}, changes.Command{Name: "accept", Target: "new"})
	if err == nil || errors.Unwrap(err) == nil || errors.Unwrap(err).Error() != "check new membership" || got.GroupID != "" || orig != f.Image {
		t.Fatalf("no binding committed %v group %s", err, got.GroupID)
	}
}

func departureFixture() *testkit.Fixture {
	f := testkit.New()
	f.Now = time.Now().UTC().Truncate(time.Microsecond)
	f.Engine.Register("leaveBook", changes.Policy{HumanOnly: true}, func(ed *changes.Editor, _ changes.Command) (changes.Result, error) {
		m, _ := ed.Get("member", ed.Actor.MemberID)
		m.Data["status"] = "left"
		left, err := ed.Update(m, &m.Version, m.Data)
		if err != nil {
			return changes.Result{}, err
		}
		return changes.Result{Body: left.Public()}, ed.DeleteAfterDeparture()
	})
	f.Engine.Register("recover", changes.Policy{HumanOnly: true, AllowDeleted: true}, func(ed *changes.Editor, _ changes.Command) (changes.Result, error) {
		book, err := ed.RestoreBook()
		return changes.Result{Body: book.Public()}, err
	})
	return f
}

func TestLastDepartureCanOnlyBeListedReplayedAndRecovered(t *testing.T) {
	f := departureFixture()
	req := f.Request()
	req.IdempotencyKey = "last-departure"
	cmd := changes.Command{Name: "leaveBook"}
	first := success(t, f, req, cmd)
	if len(f.Delta.Ops) != 2 || f.Delta.Ops[1].Action != "delete" || f.Delta.Ops[1].After.Kind != "book" {
		t.Fatal("departure did not delete book in the same group")
	}
	if again := success(t, f, req, cmd); again.GroupID != first.GroupID || core.Object(again.Body).String("status") != "left" {
		t.Fatal("lost idempotent departure")
	}
	req.IdempotencyKey = "unrelated"
	_, err := f.Engine.Execute(t.Context(), req, cmd)
	_ = expect(t, err, core.NotFound, "")
	err = f.Engine.Read(t.Context(), f.Actor, f.BookID, func(*changes.View) error { t.Fatal("ordinary read reached deleted book"); return nil })
	_ = expect(t, err, core.NotFound, "")
	checkLibrary := func(actor core.Actor, want int) {
		t.Helper()
		count := 0
		listErr := f.Engine.Books(t.Context(), actor, false, func(v *changes.View) error {
			count++
			if v.Book().DeletedAt == nil || v.Actor.MemberID != f.Actor.MemberID {
				t.Fatal("invalid recovery identity")
			}
			return nil
		})
		if listErr != nil || count != want {
			t.Fatalf("library size=%d want=%d, %v", count, want, listErr)
		}
	}
	checkLibrary(f.Actor, 1)
	checkLibrary(core.Actor{UserID: f.Actor.UserID, Via: core.MCP, AIConnectionID: core.NewID(), Connection: &core.Connection{BookIDs: []string{f.BookID}}}, 0)
	f.Now = f.Now.Add(168 * time.Hour)
	checkLibrary(f.Actor, 0)
	recoverBook := changes.Command{Name: "recover"}
	_, err = f.Engine.Execute(t.Context(), f.Request(), recoverBook)
	_ = expect(t, err, core.NotFound, "")
	f.Now = f.Now.Add(-time.Microsecond)
	success(t, f, f.Request(), recoverBook)
	b := f.Image.Records[core.Key{Kind: "book", ID: f.BookID}]
	m := f.Image.Records[core.Key{Kind: "member", ID: f.Actor.MemberID}]
	if b.DeletedAt != nil || b.Data["_recover_member_id"] != nil || m.Version != 3 || m.Data.String("status") != "active" || m.Data.String("_user_id") != f.Actor.UserID || len(f.Delta.Ops) != 2 {
		t.Fatal("recovery must reactivate the same member and clear the tombstone together")
	}
}
func TestDepartureCannotBypassApprovalOrDeleteBeforeLeaving(t *testing.T) {
	f := departureFixture()
	f.Engine.Register("early", changes.Policy{}, func(ed *changes.Editor, _ changes.Command) (changes.Result, error) {
		return changes.Result{}, ed.DeleteAfterDeparture()
	})
	_, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "early"})
	_ = expect(t, err, core.NotFound, "")
	f.Seed("member", "", core.Data{"name": "小禾", "status": "active", "_user_id": core.NewID()})
	_, err = f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "leaveBook"})
	_ = expect(t, err, core.NeedsSecondApproval, "")
	if len(f.Image.Groups) != 0 || f.Image.Records[core.Key{Kind: "member", ID: f.Actor.MemberID}].Data.String("status") != "active" {
		t.Fatal("invalid departure leaked changes")
	}
}
