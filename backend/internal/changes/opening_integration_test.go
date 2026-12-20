//go:build integration

package changes_test

import (
	"crypto/sha256"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/books"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
	"github.com/Nanako1900/TravelPaper/backend/internal/oauth"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

type openingFixture struct {
	engine *changes.Engine
	owner  core.Actor
	ai     core.Actor
	store  session.Reader
	digest [32]byte
}

func openingDB(t *testing.T, hold bool) *openingFixture {
	t.Helper()
	pool := testdb.New(t)
	ctx := t.Context()
	a := core.Actor{UserID: core.NewID(), Via: core.Web}
	_, err := pool.Exec(ctx, `INSERT INTO tp_users (id,provider,subject,display_name) VALUES ($1,'dev',$2,'阿树')`, a.UserID, core.NewID())
	testdb.Require(t, err)
	s := session.New(pool, "")
	c := oauth.Client{ID: core.NewID(), Name: "示例之旅", RedirectURIs: []string{"http://127.0.0.1/callback"}}
	testdb.Require(t, s.RegisterClient(ctx, c))
	code := oauth.Code{ClientID: c.ID, Hash: sha256.Sum256([]byte(core.NewID())), Challenge: core.NewID(), RedirectURI: c.RedirectURIs[0]}
	testdb.Require(t, s.SaveCode(ctx, code.Hash, oauth.Grant{UserID: a.UserID, ClientID: c.ID, Challenge: code.Challenge,
		RedirectURI: code.RedirectURI, Scope: "mcp", Write: true, CanCreateBooks: true, HoldChanges: hold}))
	pair := oauth.Pair{Access: sha256.Sum256([]byte(core.NewID()))}
	_, err = s.Exchange(ctx, code, pair)
	testdb.Require(t, err)
	ai, err := s.ResolveToken(ctx, pair.Access)
	testdb.Require(t, err)
	engine := changes.New(pool)
	books.Register(engine)
	members.Register(engine)
	return &openingFixture{engine, a, ai, s, pair.Access}
}
func (f *openingFixture) create(t *testing.T, key string) changes.Result {
	t.Helper()
	result, err := f.engine.Execute(t.Context(), changes.Request{Actor: f.ai, IdempotencyKey: key}, changes.Command{Name: "createBook", Input: core.Data{
		"title": "示例之旅", "start_date": "2026-12-01", "end_date": "2026-12-03", "timezone": "Asia/Tokyo", "local_currency": "JPY", "settle_currency": "CNY", "member_names": []string{"小禾"}}})
	testdb.Require(t, err)
	return result
}

func TestHeldOpeningLeavesNoBookBeforeApprovalAndBindsOnlyRequester(t *testing.T) {
	f := openingDB(t, true)
	ctx := t.Context()
	id := heldResult(t, f.create(t, "request"))
	if heldResult(t, f.create(t, "request")) != id {
		t.Fatal("duplicate proposal")
	}
	pending, err := f.engine.Openings(ctx, f.owner)
	testdb.Require(t, err)
	book := pending[id]
	if !core.ValidID(book) || len(pending) != 1 {
		t.Fatal("not visible to owner")
	}
	err = f.engine.Books(ctx, f.owner, true, func(*changes.View) error { t.Fatal("unapproved book is live"); return nil })
	testdb.Require(t, err)
	detail, err := f.engine.ReadChange(ctx, f.owner, book, id)
	testdb.Require(t, err)
	if detail.String("status") != "held" || value(t, detail["op_count"]) != 3 {
		t.Fatal("wrong pending group")
	}
	stranger := core.Actor{UserID: core.NewID(), Via: core.Web}
	_, err = f.engine.ReadChange(ctx, stranger, book, id)
	_ = expect(t, err, core.NotFound, "")
	cmd := changes.Command{Name: "confirmChangeSet", Target: id}
	_, err = f.engine.Execute(ctx, changes.Request{Actor: stranger, BookID: book}, cmd)
	_ = expect(t, err, core.NotFound, "")
	_, err = f.engine.Execute(ctx, changes.Request{Actor: f.ai, BookID: book}, cmd)
	_ = expect(t, err, core.HumanOnly, "")
	out, err := f.engine.Execute(ctx, changes.Request{Actor: f.owner, BookID: book}, cmd)
	testdb.Require(t, err)
	if out.GroupID != id || core.Object(out.Body)["status"] != "applied" || !core.ValidID(core.Object(out.Body).String("pre_snapshot_id")) {
		t.Fatal("wrong confirmed group")
	}
	after, err := f.engine.Openings(ctx, f.owner)
	testdb.Require(t, err)
	if len(after) != 0 {
		t.Fatal("approval still requested")
	}
	f.verify(t, book, id)
}

func (f *openingFixture) verify(t *testing.T, id, group string) {
	t.Helper()
	ctx := t.Context()
	ai, err := f.store.ResolveToken(ctx, f.digest)
	testdb.Require(t, err)
	if len(ai.Connection.BookIDs) != 1 || ai.Connection.BookIDs[0] != id {
		t.Fatal("wrong connection scope")
	}
	conns, err := f.store.Connections(ctx, f.owner.UserID)
	testdb.Require(t, err)
	if len(conns) != 1 || conns[0].Version != 2 {
		t.Fatal("scope version not advanced")
	}
	testdb.Require(t, f.engine.ReadSnapshots(ctx, ai, id, func(v *changes.View) error {
		if v.Book().Data.String("title") != "示例之旅" || len(v.List("member")) != 2 || len(v.List("invite")) != 0 {
			t.Fatal("unexpected book content")
		}
		for _, m := range v.List("member") {
			if m.Data.String("name") == "阿树" && (m.ID != v.Actor.MemberID || m.Data.String("_user_id") != f.owner.UserID) || m.Data.String("name") == "小禾" && m.Data["_user_id"] != nil {
				t.Fatal("wrong account binding")
			}
		}
		ss := v.Snapshots()
		if len(ss) != 1 || ss[0].GroupID != group || ss[0].View.Book().ID != "" {
			t.Fatal("expected one empty pre-creation snapshot")
		}
		return nil
	}))
}
func TestDiscardOpeningLeavesNoMembershipOrGrant(t *testing.T) {
	f := openingDB(t, true)
	ctx := t.Context()
	id := heldResult(t, f.create(t, ""))
	pending, err := f.engine.Openings(ctx, f.owner)
	testdb.Require(t, err)
	out, err := f.engine.Execute(ctx, changes.Request{Actor: f.owner, BookID: pending[id]}, changes.Command{Name: "discardChangeSet", Target: id})
	testdb.Require(t, err)
	if core.Object(out.Body)["status"] != "discarded" {
		t.Fatal("wrong decision")
	}
	err = f.engine.Read(ctx, f.owner, pending[id], func(*changes.View) error { t.Fatal("discarded book readable"); return nil })
	_ = expect(t, err, core.NotFound, "")
	a, err := f.store.ResolveToken(ctx, f.digest)
	testdb.Require(t, err)
	if len(a.Connection.BookIDs) != 0 {
		t.Fatal("permission survived discard")
	}
}
func TestAICreateBookExtendsOnlyActiveGrantAndRejectsStaleAuthority(t *testing.T) {
	f := openingDB(t, false)
	ctx := t.Context()
	r := f.create(t, "")
	id := core.Object(r.Body).String("id")
	if r.Status != 201 || !core.ValidID(id) {
		t.Fatal("book not published")
	}
	f.verify(t, id, r.GroupID)
	ai, err := f.store.ResolveToken(ctx, f.digest)
	testdb.Require(t, err)
	req := changes.Request{Actor: ai, BookID: id}
	version := int64(1)
	cmd := changes.Command{Name: "patchBook", Target: id, Version: &version, Input: core.Data{"title": "星原"}}
	_, err = f.store.PatchConnection(ctx, f.owner.UserID, ai.AIConnectionID, 2, core.Data{"hold_changes": true})
	testdb.Require(t, err)
	_, err = f.engine.Execute(ctx, req, cmd)
	_ = expect(t, err, core.Forbidden, "")
	testdb.Require(t, f.store.DeleteConnection(ctx, f.owner.UserID, ai.AIConnectionID, 3))
	_, err = f.engine.Execute(ctx, req, cmd)
	_ = expect(t, err, core.Unauthenticated, "")
	testdb.Require(t, f.engine.Read(ctx, f.owner, id, func(v *changes.View) error {
		if v.Book().Data["title"] != "示例之旅" || v.Book().Version != 1 {
			t.Fatal("stale authority changed the book")
		}
		return nil
	}))
}
