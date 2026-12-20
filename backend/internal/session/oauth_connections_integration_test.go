//go:build integration

package session_test

import (
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/oauth"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestOAuthResolutionUsesCurrentAccountAndSettingsWithoutSlidingExpiry(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	pair := f.issue(t)
	c := f.connections(t, 1)[0]
	if !core.ValidID(c.ID) || c.Version != 1 || c.LastUsedAt != nil || c.CreatedAt.IsZero() ||
		c.CreatedAt != c.UpdatedAt || c.CreatedAt.Location() != time.UTC || c.ClientName != f.client.Name ||
		c.Access != "write" || !c.CanCreateBooks || c.HoldChanges || !slices.Equal(c.BookIDs, f.grant.BookIDs) {
		t.Fatal("connection does not reflect the approved grant")
	}
	picture := "https://example.invalid/avatar"
	_, err := f.db.Exec(ctx, "UPDATE tp_users SET display_name = $2, avatar_url = $3 WHERE id = $1",
		f.grant.UserID, "团团", picture)
	testdb.Require(t, err)
	actor, err := f.ResolveToken(ctx, pair.Access)
	testdb.Require(t, err)
	want := core.Actor{
		UserID: f.grant.UserID, Via: core.MCP, AIConnectionID: c.ID,
		Account: &core.User{ID: f.grant.UserID, DisplayName: "团团", AvatarURL: &picture},
		Connection: &core.Connection{
			ClientName: f.client.Name, BookIDs: f.grant.BookIDs, Write: true, CanCreateBooks: true,
		},
	}
	if !reflect.DeepEqual(actor, want) {
		t.Fatal("access token did not resolve to the owner's current MCP identity")
	}
	used := f.connections(t, 1)[0]
	if used.LastUsedAt == nil || used.LastUsedAt.Before(c.CreatedAt) || used.LastUsedAt.Location() != time.UTC {
		t.Fatal("successful resolution did not update activity")
	}
	c.LastUsedAt = used.LastUsedAt
	if !reflect.DeepEqual(c, used) {
		t.Fatal("activity changed connection settings or version")
	}
	var fixed bool
	testdb.Require(t, f.db.QueryRow(ctx, `SELECT expires_at = created_at + interval '1 hour'
		FROM tp_oauth_tokens WHERE token_hash = $1`, pair.Access[:]).Scan(&fixed))
	if !fixed {
		t.Fatal("access token lifetime changed on use")
	}
}

func TestOAuthConnectionPatchNarrowsExistingBearerAndDisconnectsImmediately(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	pair := f.issue(t)
	c := f.connections(t, 1)[0]
	patch := core.Data{"book_ids": f.grant.BookIDs[1:], "access": "read", "can_create_books": false, "hold_changes": true}
	got, err := f.PatchConnection(ctx, f.grant.UserID, c.ID, c.Version, patch)
	testdb.Require(t, err)
	if got.ID != c.ID || got.Version != 2 || got.CreatedAt != c.CreatedAt || !got.UpdatedAt.After(c.UpdatedAt) ||
		got.Access != "read" || got.CanCreateBooks || !got.HoldChanges || !slices.Equal(got.BookIDs, f.grant.BookIDs[1:]) {
		t.Fatal("scope update lost a field or version")
	}
	actor, err := f.ResolveToken(ctx, pair.Access)
	testdb.Require(t, err)
	if actor.Connection.Write || actor.Connection.CanCreateBooks || !actor.Connection.HoldChanges ||
		!slices.Equal(actor.Connection.BookIDs, got.BookIDs) {
		t.Fatal("existing token retained an old permission")
	}
	got, err = f.PatchConnection(ctx, f.grant.UserID, c.ID, got.Version, core.Data{"book_ids": []string{}})
	testdb.Require(t, err)
	if got.BookIDs == nil || len(got.BookIDs) != 0 || got.Access != "read" || got.CanCreateBooks ||
		!got.HoldChanges || got.Version != 3 || got.LastUsedAt == nil {
		t.Fatal("empty selection did not clear only the allowed books")
	}
	stale := f.DeleteConnection(ctx, f.grant.UserID, c.ID, c.Version)
	checkOwnerConflict(t, stale, got)
	testdb.Require(t, f.DeleteConnection(ctx, f.grant.UserID, c.ID, got.Version))
	f.connections(t, 0)
	_, err = f.ResolveToken(ctx, pair.Access)
	reject(t, err, core.Unauthenticated)
	_, err = f.Rotate(ctx, f.client.ID, pair.Refresh, newPair())
	reject(t, err, core.Unauthenticated)
	reject(t, f.DeleteConnection(ctx, f.grant.UserID, c.ID, got.Version), core.NotFound)
	var count int
	testdb.Require(t, f.db.QueryRow(ctx, "SELECT count(*) FROM tp_oauth_tokens").Scan(&count))
	if count != 0 {
		t.Fatal("disconnect retained token digests")
	}
}

func checkOwnerConflict(t *testing.T, err error, want oauth.Connection) {
	t.Helper()
	d, ok := errors.AsType[*core.Error](err)
	if !ok || d.Code != core.VersionConflict || !reflect.DeepEqual(d.Current, want) {
		t.Fatal("version conflict must carry the owner's current connection")
	}
}

func TestOAuthConnectionValidatesMergedAccessAfterOwnerAndVersion(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	f.issue(t)
	c := f.connections(t, 1)[0]
	invalid := core.Data{"access": "read", "can_create_books": true}
	_, err := f.PatchConnection(ctx, f.other, c.ID, c.Version, invalid)
	reject(t, err, core.NotFound)
	_, err = f.PatchConnection(ctx, f.grant.UserID, c.ID, c.Version+1, invalid)
	checkOwnerConflict(t, err, c)

	checkRejected := func(patch core.Data) {
		t.Helper()
		_, patchErr := f.PatchConnection(ctx, f.grant.UserID, c.ID, c.Version, patch)
		d, ok := errors.AsType[*core.Error](patchErr)
		if !ok || d.Code != core.InvalidRequest || !slices.Equal(d.Fields, []string{"can_create_books"}) {
			t.Fatal("expected invalid_request on can_create_books")
		}
		if !reflect.DeepEqual(c, f.connections(t, 1)[0]) {
			t.Fatal("rejected patch changed the grant or version")
		}
	}
	checkRejected(invalid)
	checkRejected(core.Data{"access": "read"})
	c, err = f.PatchConnection(ctx, f.grant.UserID, c.ID, c.Version,
		core.Data{"access": "read", "can_create_books": false})
	testdb.Require(t, err)
	checkRejected(core.Data{"can_create_books": true})
	c, err = f.PatchConnection(ctx, f.grant.UserID, c.ID, c.Version,
		core.Data{"access": "write", "can_create_books": true})
	testdb.Require(t, err)
	if c.Version != 3 || c.Access != "write" || !c.CanCreateBooks {
		t.Fatal("changing both permissions together should succeed")
	}
}

func TestOAuthForeignConnectionHiddenEvenOnVersionConflict(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	f.issue(t)
	c := f.connections(t, 1)[0]
	other, err := f.Connections(ctx, f.other)
	testdb.Require(t, err)
	if other == nil || len(other) != 0 {
		t.Fatal("another account's connection appeared in the list")
	}
	for _, v := range []int64{c.Version, c.Version + 1} {
		_, updateErr := f.PatchConnection(ctx, f.other, c.ID, v, core.Data{"access": "read"})
		for _, failure := range []error{updateErr, f.DeleteConnection(ctx, f.other, c.ID, v)} {
			d, ok := errors.AsType[*core.Error](failure)
			if !ok || d.Code != core.NotFound || d.Current != nil {
				t.Fatal("foreign grant disclosed its existence or settings")
			}
		}
	}
	if !reflect.DeepEqual(c, f.connections(t, 1)[0]) {
		t.Fatal("another account changed the connection")
	}
}

func TestOAuthConcurrentEditsRequireCurrentVersion(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	f.issue(t)
	c := f.connections(t, 1)[0]
	type outcome struct {
		conn oauth.Connection
		err  error
	}
	out := make(chan outcome, 2)
	var wg sync.WaitGroup
	for _, patch := range []core.Data{{"hold_changes": true}, {"access": "read", "can_create_books": false}} {
		wg.Go(func() {
			value, err := f.PatchConnection(ctx, f.grant.UserID, c.ID, c.Version, patch)
			out <- outcome{value, err}
		})
	}
	wg.Wait()
	first, second := <-out, <-out
	if first.err != nil {
		first, second = second, first
	}
	testdb.Require(t, first.err)
	current := f.connections(t, 1)[0]
	if current.Version != 2 || !reflect.DeepEqual(current, first.conn) ||
		(current.Access == "read") == current.HoldChanges || current.CanCreateBooks != current.HoldChanges {
		t.Fatal("concurrent edits lost or combined a change")
	}
	checkOwnerConflict(t, second.err, current)
}

func TestOAuthConnectionListNewestFirstWithIDTieBreak(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	for range 3 {
		f.issue(t)
	}
	list := f.connections(t, 3)
	if list[0].CreatedAt.Before(list[1].CreatedAt) || list[1].CreatedAt.Before(list[2].CreatedAt) {
		t.Fatal("expected newest connection first")
	}
	_, err := f.db.Exec(ctx, "UPDATE tp_ai_connections SET created_at = now()")
	testdb.Require(t, err)
	list = f.connections(t, 3)
	if list[0].ID <= list[1].ID || list[1].ID <= list[2].ID {
		t.Fatal("expected descending id when creation times match")
	}
}

func TestOAuthBookSelectionPresenceDistinguishesClearFromOmission(t *testing.T) {
	f := newGrant(t)
	ctx := t.Context()
	pair := f.issue(t)
	c := f.connections(t, 1)[0]
	kept, err := f.PatchConnection(ctx, f.grant.UserID, c.ID, c.Version, core.Data{"hold_changes": true})
	testdb.Require(t, err)
	if !slices.Equal(kept.BookIDs, c.BookIDs) {
		t.Fatal("omitted selection changed granted books")
	}
	// A validated empty selection can be represented as a nil Go slice.
	empty, err := f.PatchConnection(ctx, f.grant.UserID, c.ID, kept.Version, core.Data{"book_ids": []string(nil)})
	testdb.Require(t, err)
	actor, err := f.ResolveToken(ctx, pair.Access)
	testdb.Require(t, err)
	if empty.BookIDs == nil || len(empty.BookIDs) != 0 || len(actor.Connection.BookIDs) != 0 {
		t.Fatal("explicit empty selection retained previous book permissions")
	}
}
