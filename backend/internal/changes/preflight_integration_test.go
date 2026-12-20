//go:build integration

package changes_test

import (
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestPreflightUsesLiveGrantAndLeavesBookUnchanged(t *testing.T) {
	f := openingDB(t, false)
	opened := f.create(t, "book")
	ctx := t.Context()
	actor, err := f.store.ResolveToken(ctx, f.digest)
	testdb.Require(t, err)
	book := actor.Connection.BookIDs[0]
	req := changes.Request{Actor: actor, BookID: book}
	before, err := f.engine.ReadChange(ctx, f.owner, book, opened.GroupID)
	testdb.Require(t, err)
	preview := func(ed *changes.Editor, _ changes.Command) (changes.Result, error) {
		_, createErr := ed.Create("item", "", core.Data{"title": "雾川"}, "")
		return changes.Result{}, createErr
	}
	f.engine.Register("addPhoto", changes.Policy{}, preview)
	check := f.engine.UploadPreflight(req, []changes.Command{{Name: "addPhoto"}}, "星原", preview)
	testdb.Require(t, check(ctx))
	conflict := f.engine.UploadPreflight(req, []changes.Command{{Name: "addPhoto"}}, "", func(ed *changes.Editor, _ changes.Command) (changes.Result, error) {
		var stale int64
		_, checkErr := ed.Check("book", book, &stale)
		return changes.Result{}, checkErr
	})
	if problem := expect(t, conflict(ctx), core.VersionConflict, ""); problem.Current == nil {
		t.Fatal("authorized conflict did not carry the current version")
	}
	after, err := f.engine.ReadChange(ctx, f.owner, book, opened.GroupID)
	testdb.Require(t, err)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("preview changed the open group")
	}
	testdb.Require(t, f.engine.Read(ctx, f.owner, book, func(v *changes.View) error {
		if len(v.List("item")) != 0 {
			t.Fatal("preview inserted an item")
		}
		return nil
	}))
	connections, err := f.store.Connections(ctx, f.owner.UserID)
	testdb.Require(t, err)
	testdb.Require(t, f.store.DeleteConnection(ctx, f.owner.UserID, actor.AIConnectionID, connections[0].Version))
	// The actor still carries its former grant. The database is authoritative.
	_ = expect(t, check(ctx), core.Unauthenticated, "")
	if problem := expect(t, conflict(ctx), core.Unauthenticated, ""); problem.Current != nil {
		t.Fatal("revoked connection saw current data")
	}
}
