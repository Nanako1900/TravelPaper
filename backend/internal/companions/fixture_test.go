package companions

import (
	"crypto/rand"
	"errors"
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
)

type book struct {
	*testkit.Fixture
	service Service
}

func newBook() *book {
	b := &book{testkit.New(), Service{PublicURL: "https://travel.example.org", Secret: rand.Text() + rand.Text()}}
	members.Register(b.Engine)
	b.service.Register(b.Engine)
	data := b.record("book", b.BookID).Data
	data["start_date"], data["end_date"], data["pending_deletion"] = "2026-12-28", "2027-01-01", nil
	b.Actor.Account = &core.User{ID: b.Actor.UserID, DisplayName: "阿树"}
	return b
}

func account(name string) core.Actor {
	url := "https://example.org/avatar"
	user := &core.User{ID: core.NewID(), DisplayName: name, AvatarURL: &url}
	return core.Actor{Via: core.Web, Account: user, UserID: user.ID}
}

func (b *book) addActor(name string, order int) core.Actor {
	a := account(name)
	a.MemberID = b.Seed("member", "", core.Data{
		"name": name, "order": order, "color": order - 1, "_user_id": a.UserID,
		"status": "active", "avatar_url": a.Account.AvatarURL, "pending_removal": nil,
	}).ID
	return a
}

func (b *book) record(kind, id string) core.Record {
	return b.Image.Records[core.Key{Kind: kind, ID: id}]
}

func (b *book) request(a core.Actor) changes.Request {
	return changes.Request{Actor: a, BookID: b.BookID}
}

func action(name, target string, version int64) changes.Command {
	return changes.Command{Name: name, Target: target, Version: &version}
}

func (b *book) write(t *testing.T, req changes.Request, cmd changes.Command, status int) changes.Result {
	t.Helper()
	res, err := b.Engine.Execute(t.Context(), req, cmd)
	if err != nil || res.Status != status {
		t.Fatalf("%s status = %d, want %d, error %v", cmd.Name, res.Status, status, err)
	}
	author := req.Actor.MemberID
	if cmd.Name == "acceptInvite" {
		author = core.Object(res.Body).String("member_id")
	}
	g := b.Image.Groups[res.GroupID]
	if !core.ValidID(res.GroupID) || g == nil || g.BookID != b.BookID || g.MemberID != author ||
		g.UserID != req.Actor.UserID || g.Summary != nil || g.Via != core.Web || g.Status != "applied" || len(g.Ops) == 0 {
		t.Fatalf("%s missing applied group or wrong author", cmd.Name)
	}
	for _, op := range g.Ops {
		if op.GroupID != res.GroupID || op.After.BookID != b.BookID || op.After.By != author {
			t.Fatalf("%s operation attributed to wrong group, book or member", cmd.Name)
		}
	}
	return res
}

func (b *book) reject(t *testing.T, req changes.Request, cmd changes.Command, want error) {
	t.Helper()
	image := b.Image
	res, err := b.Engine.Execute(t.Context(), req, cmd)
	got, ok := errors.AsType[*core.Error](err)
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("%s error = %+v (%v), want %v", cmd.Name, got, err, want)
	}
	if res != (changes.Result{}) || image != b.Image {
		t.Fatalf("%s returned data or committed a rejected action", cmd.Name)
	}
}

func (b *book) inaccessible(t *testing.T, a core.Actor) {
	t.Helper()
	err := b.Engine.Read(t.Context(), a, b.BookID, func(*changes.View) error {
		t.Fatal("reader without active membership reached a book view")
		return nil
	})
	if problem, ok := errors.AsType[*core.Error](err); !ok || problem.Code != core.NotFound {
		t.Fatalf("read error = %v, want not_found", err)
	}
}

func (b *book) cannotUndo(t *testing.T, group string) {
	t.Helper()
	before := b.Image.Records
	res, err := b.Engine.Execute(t.Context(), b.Request(), changes.Command{Name: "revertChangeSet", Target: group})
	results, ok := core.Object(res.Body)["results"].([]core.Data)
	if err != nil || !ok || len(results) != len(b.Image.Groups[group].Ops) ||
		res.GroupID != "" || !reflect.DeepEqual(before, b.Image.Records) {
		t.Fatalf("identity or invitation change was reversible, error %v", err)
	}
	for _, item := range results {
		if item["outcome"] != "skipped" || item["reason"] != "changed_since" {
			t.Fatal("unexpected outcome for protected operation")
		}
	}
}
