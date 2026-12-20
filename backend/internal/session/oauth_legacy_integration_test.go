//go:build integration

package session_test

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/store"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

// Simulate the conflicting choice allowed by the old consent page.
// The migration must work on a populated database without rewriting grants.
func TestLegacyReadOnlyChoicesCannotCreateBooksOrBreakExistingGrants(t *testing.T) {
	for _, operation := range []string{"authorize", "use", "rotate", "edit"} {
		t.Run(operation, func(t *testing.T) {
			f := newGrant(t)
			ctx := t.Context()
			pair := f.issue(t)
			old := f.connections(t, 1)[0]
			pending := f.authorize(t)
			var version int
			testdb.Require(t, f.db.QueryRow(ctx, "SELECT max(version) FROM tp_schema_migrations").Scan(&version))
			for ; version > 11; version-- {
				testdb.Require(t, store.Migrate(ctx, f.db, "down"))
			}
			_, err := f.db.Exec(ctx, "UPDATE tp_ai_connections SET access='read';UPDATE tp_oauth_codes SET access='read'")
			testdb.Require(t, err)
			testdb.Require(t, store.Migrate(ctx, f.db, "up"))
			switch operation {
			case "authorize":
				pair = newPair()
				_, err = f.Exchange(ctx, pending, pair)
				testdb.Require(t, err)
				var canCreate bool
				testdb.Require(t, f.db.QueryRow(ctx, "SELECT can_create_books FROM tp_ai_connections WHERE id<>$1", old.ID).Scan(&canCreate))
				if canCreate {
					t.Fatal("old code elevated a read-only grant")
				}
			case "use":
				actor, readErr := f.ResolveToken(ctx, pair.Access)
				testdb.Require(t, readErr)
				if actor.Connection.Write || actor.Connection.CanCreateBooks {
					t.Fatal("read-only token can create a book")
				}
			case "rotate":
				next := newPair()
				_, err = f.Rotate(ctx, f.client.ID, pair.Refresh, next)
				testdb.Require(t, err)
				pair = next
			case "edit":
				if c := f.connections(t, 1)[0]; c.CanCreateBooks || c.Access != "read" {
					t.Fatal("legacy option visible as an active permission")
				}
				changed, editErr := f.PatchConnection(ctx, f.grant.UserID, old.ID, old.Version, core.Data{"access": "write"})
				testdb.Require(t, editErr)
				if changed.CanCreateBooks {
					t.Fatal("restoring write access unexpectedly enabled book creation")
				}
			}
			if operation != "authorize" {
				c := f.connections(t, 1)[0]
				if c.Version != old.Version+1 || c.CanCreateBooks {
					t.Fatal("first use or edit did not clear and version the legacy setting")
				}
			}
			actor, err := f.ResolveToken(ctx, pair.Access)
			testdb.Require(t, err)
			if actor.Connection.CanCreateBooks || actor.Connection.Write != (operation == "edit") {
				t.Fatal("inconsistent effective permissions")
			}
			if operation != "authorize" && f.connections(t, 1)[0].Version != old.Version+1 {
				t.Fatal("unrelated use changed connection version")
			}
		})
	}
}
