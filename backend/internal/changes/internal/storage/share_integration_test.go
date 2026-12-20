//go:build integration

package storage

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/store"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func (f fixture) share() core.Record {
	return f.record("share", f.BookID, core.Data{
		"enabled": true, "mode": "live", "expires_at": nil, "expires_on": nil,
		"include": core.Data{"ledger": false, "tax_refunds": false, "stay_names": false, "external_photos": false},
		"_digest": strings.Repeat("a", 64), "_nonce": strings.Repeat("b", 64),
	})
}

func putShareRecord(t *testing.T, repo state.Repository, f fixture, r core.Record) error {
	t.Helper()
	return write(t, repo, f.Scope, &state.Delta{Records: []core.Record{r}})
}

func wantShareLookup(t *testing.T, repo state.Repository, digest, want string) {
	t.Helper()
	got, err := repo.ShareBook(t.Context(), digest)
	if want == "" {
		wantMissing(t, err)
	} else {
		testdb.Require(t, err)
	}
	if got.BookID != want {
		t.Fatal("share returned an unexpected book identifier")
	}
}

func TestShareBookSeparatesInvitationsAndRevokesRotatedOrClosedLinks(t *testing.T) {
	repo := New(testdb.New(t))
	f, other := newBook(t, repo), newBook(t, repo)
	s := f.share()
	first, next := s.Data.String("_digest"), strings.Repeat("1", 64)
	invite := other.record("invite", other.BookID, core.Data{"enabled": true, "_digest": first})
	testdb.Require(t, putShareRecord(t, repo, other, invite))
	wantShareLookup(t, repo, first, "")
	testdb.Require(t, putShareRecord(t, repo, f, s))
	wantShareLookup(t, repo, first, f.BookID)
	wantShareLookup(t, repo, next, "")
	got, err := repo.InviteBook(t.Context(), first)
	testdb.Require(t, err)
	if got != other.BookID {
		t.Fatal("an invitation resolved the share with the same digest")
	}

	s.Version, s.Data["_digest"], s.Data["_nonce"] = 2, next, strings.Repeat("2", 64)
	testdb.Require(t, putShareRecord(t, repo, f, s))
	wantShareLookup(t, repo, first, "")
	wantShareLookup(t, repo, next, f.BookID)
	s.Version, s.Data["enabled"], s.Data["_digest"], s.Data["_nonce"] = 3, false, nil, nil
	testdb.Require(t, putShareRecord(t, repo, f, s))
	wantShareLookup(t, repo, next, "")
}

func TestShareBookAllowsArchiveAndRejectsPrivateOrDeletedBooks(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	s := f.share()
	testdb.Require(t, putShareRecord(t, repo, f, s))
	book := read(t, repo, f.Scope).Records[core.Key{Kind: "book", ID: f.BookID}]
	book.Version, book.Data["archived"] = 2, true
	testdb.Require(t, putShareRecord(t, repo, f, book))
	wantShareLookup(t, repo, s.Data.String("_digest"), f.BookID)
	book.Version, book.PrivateTo = 3, f.UserID
	testdb.Require(t, putShareRecord(t, repo, f, book))
	wantShareLookup(t, repo, s.Data.String("_digest"), "")
	book.Version, book.PrivateTo, book.DeletedAt = 4, "", &f.Now
	testdb.Require(t, putShareRecord(t, repo, f, book))
	wantShareLookup(t, repo, s.Data.String("_digest"), "")
}

func TestShareBookChecksScopeAndEnabledEvenWithoutSchemaConstraints(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f, other := newBook(t, repo), newBook(t, repo)
	s := f.share()
	testdb.Require(t, putShareRecord(t, repo, f, s))
	// In this disposable schema alone, remove the independent write guards
	// so an invalid row can exercise each read predicate with a valid digest.
	_, err := pool.Exec(t.Context(), `ALTER TABLE tp_entities DETACH PARTITION tp_shares;
		ALTER TABLE tp_shares DROP CONSTRAINT tp_shares_key, DROP CONSTRAINT tp_shares_shared,
		DROP CONSTRAINT tp_shares_credentials, DROP CONSTRAINT tp_shares_enabled`)
	testdb.Require(t, err)
	for _, tc := range []struct {
		name, kind, key, private, want string
		enabled                        any
	}{
		{"valid", "share", f.BookID, "", f.BookID, true},
		{"wrong kind", "invite", f.BookID, "", "", true},
		{"another book", "share", other.BookID, "", "", true},
		{"private", "share", f.BookID, f.UserID, "", true},
		{"disabled", "share", f.BookID, "", "", false},
		{"string flag", "share", f.BookID, "", "", "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s.Data["enabled"] = tc.enabled
			_, updateErr := pool.Exec(t.Context(), `UPDATE tp_shares
				SET kind=$1, entity_key=$2, private_to=nullif($3,'')::uuid, data=$4`,
				tc.kind, tc.key, tc.private, s.Data)
			testdb.Require(t, updateErr)
			wantShareLookup(t, repo, s.Data.String("_digest"), tc.want)
		})
	}
}

func TestShareBookRejectsMalformedDigestsBeforeQueryAndReportsSQLStep(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	_, err := pool.Exec(t.Context(), "ALTER TABLE tp_shares RENAME TO test_missing_shares")
	testdb.Require(t, err)
	for _, digest := range []string{"", strings.Repeat("a", 63), strings.Repeat("a", 65),
		strings.Repeat("A", 64), strings.Repeat("x", 64), strings.Repeat("a", 64) + "\n"} {
		wantShareLookup(t, repo, digest, "")
	}
	id, err := repo.ShareBook(t.Context(), strings.Repeat("f", 64))
	wantStep(t, err, "resolve share")
	wantSQLState(t, err, "42P01")
	if id.BookID != "" {
		t.Fatal("SQL failure returned a book identifier")
	}
}

func TestShareSchemaRequiresExistingBookMatchingKeyAndPublicSettings(t *testing.T) {
	repo := New(testdb.New(t))
	f, other := newBook(t, repo), newBook(t, repo)
	s := f.share()
	s.ID = other.BookID
	wantConstraint(t, putShareRecord(t, repo, f, s), "23514", "tp_shares_key")
	s.ID, s.PrivateTo = f.BookID, f.UserID
	wantConstraint(t, putShareRecord(t, repo, f, s), "23514", "tp_shares_shared")
	err := putShareRecord(t, repo, f, other.share())
	wantStep(t, err, "validate entity")
	missing := fixture{Scope: state.Scope{BookID: core.NewID(), Write: true, Now: f.Now}, member: f.member}
	err = putShareRecord(t, repo, missing, missing.share())
	wantStep(t, err, "commit book transaction")
	wantConstraint(t, err, "23503", "tp_shares_book")
	testdb.Require(t, putShareRecord(t, repo, f, f.share()))
	duplicate := f.share()
	duplicate.Data["_digest"] = strings.Repeat("c", 64)
	wantConstraint(t, putShareRecord(t, repo, f, duplicate), "23505", "tp_shares_pkey")
}

func TestShareSchemaChecksModeEnabledAndCredentials(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	on, off := f.share(), f.share()
	off.Data["enabled"] = false
	delete(off.Data, "_nonce")
	delete(off.Data, "_digest")
	reject := func(base core.Record, field, constraint string, values ...any) {
		t.Helper()
		bad := core.Clone(base)
		delete(bad.Data, field)
		wantConstraint(t, putShareRecord(t, repo, f, bad), "23514", constraint)
		for _, v := range values {
			bad.Data[field] = v
			wantConstraint(t, putShareRecord(t, repo, f, bad), "23514", constraint)
		}
	}
	reject(on, "mode", "tp_shares_mode", nil, "unknown")
	reject(off, "enabled", "tp_shares_enabled", nil, "true", 1)
	for _, field := range []string{"_digest", "_nonce"} {
		reject(on, field, "tp_shares_credentials", nil, json.Number(strings.Repeat("1", 64)),
			strings.Repeat("a", 63), strings.Repeat("a", 65), strings.Repeat("A", 64), strings.Repeat("x", 64))
		bad := core.Clone(off)
		bad.Data[field] = on.Data[field]
		wantConstraint(t, putShareRecord(t, repo, f, bad), "23514", "tp_shares_credentials")
	}
	testdb.Require(t, putShareRecord(t, repo, f, off))
	on.Version, on.Data["mode"] = 2, "final"
	testdb.Require(t, putShareRecord(t, repo, f, on))
	wantShareLookup(t, repo, on.Data.String("_digest"), f.BookID)
}

func TestShareDigestIsUniqueOnlyWhileLiveAndDeletedShareIsHidden(t *testing.T) {
	repo := New(testdb.New(t))
	f, other := newBook(t, repo), newBook(t, repo)
	s := f.share()
	digest := s.Data.String("_digest")
	testdb.Require(t, putShareRecord(t, repo, f, s))
	err := putShareRecord(t, repo, other, other.share())
	wantStep(t, err, "insert entity")
	wantConstraint(t, err, "23505", "tp_shares_digest")
	wantShareLookup(t, repo, digest, f.BookID)
	s.Version, s.DeletedAt = 2, &f.Now
	testdb.Require(t, putShareRecord(t, repo, f, s))
	wantShareLookup(t, repo, digest, "")
	testdb.Require(t, putShareRecord(t, repo, other, other.share()))
	s.Version, s.DeletedAt = 3, nil
	err = putShareRecord(t, repo, f, s)
	wantStep(t, err, "update entity")
	wantConstraint(t, err, "23505", "tp_shares_digest")
	wantShareLookup(t, repo, digest, other.BookID)
}

func TestShareMigrationProtectsSettingsAndHistoryAndPreservesBooks(t *testing.T) {
	for _, source := range []string{"empty", "settings", "history"} {
		t.Run(source, func(t *testing.T) {
			pool := testdb.New(t)
			repo := New(pool)
			f := newBook(t, repo)
			f.History = true
			s := f.share()
			constraint := "tp_shares_rollback_entities"
			switch source {
			case "settings":
				testdb.Require(t, putShareRecord(t, repo, f, s))
			case "history":
				g := f.group()
				operation(g, "create", nil, s)
				testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Groups: []*state.Group{g}, Ops: g.Ops}))
				constraint = "tp_shares_rollback_ops"
			}
			before := read(t, repo, f.Scope)
			downgradeTo(t, pool, 11)
			err := store.Migrate(t.Context(), pool, "down")
			if source == "empty" {
				testdb.Require(t, err)
				countRows(t, pool, "SELECT max(version) FROM tp_schema_migrations", 10)
				countRows(t, pool, "SELECT count(*) WHERE to_regclass('tp_shares') IS NOT NULL", 0)
			} else {
				wantConstraint(t, err, "23514", constraint)
				countRows(t, pool, "SELECT max(version) FROM tp_schema_migrations", 11)
			}
			testdb.Require(t, store.Migrate(t.Context(), pool, "up"))
			if !reflect.DeepEqual(read(t, repo, f.Scope), before) {
				t.Fatal("migration changed book data or history")
			}
			if source == "empty" {
				testdb.Require(t, putShareRecord(t, repo, f, s))
			}
			if source != "history" {
				wantShareLookup(t, repo, s.Data.String("_digest"), f.BookID)
			}
		})
	}
}
