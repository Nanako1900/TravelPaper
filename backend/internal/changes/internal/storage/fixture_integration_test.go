//go:build integration

package storage

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func wantStep(t *testing.T, err error, step string) {
	t.Helper()
	op, ok := errors.AsType[*diagnostic.StepError](err)
	if !ok || op.Module != "storage" || op.Step != step || err.Error() != step {
		t.Fatalf("expected a safe storage error at %q, got %T", step, err)
	}
}

func wantSQLState(t *testing.T, err error, code string) {
	t.Helper()
	pg, ok := errors.AsType[*pgconn.PgError](err)
	if !ok {
		t.Fatalf("expected SQLSTATE %s, got %T", code, err)
	}
	if pg.Code != code {
		t.Fatalf("SQLSTATE %s, want %s", pg.Code, code)
	}
}

func wantConstraint(t *testing.T, err error, code, name string) {
	t.Helper()
	wantSQLState(t, err, code)
	if pg, ok := errors.AsType[*pgconn.PgError](err); !ok || pg.ConstraintName != name {
		t.Fatalf("expected constraint %s", name)
	}
}

func wantMissing(t *testing.T, err error) {
	t.Helper()
	if e, ok := errors.AsType[*core.Error](err); !ok || e.Code != core.NotFound || e.Current != nil {
		t.Fatalf("expected not_found with no current data, got %T", err)
	}
}

type fixture struct {
	state.Scope
	member string
}

func newBook(t *testing.T, repo state.Repository) fixture {
	t.Helper()
	s := state.Scope{BookID: core.NewID(), Now: time.Now().UTC().Truncate(time.Microsecond), Write: true}
	f := fixture{Scope: s, member: core.NewID()}
	f.UserID = core.NewID()
	book := f.record("book", f.BookID, core.Data{"title": "示例之旅", "archived": false})
	member := f.record("member", f.member, core.Data{
		"name": "阿树", "status": "active", "order": 1, "color": 0, "_user_id": f.UserID,
	})
	// The first member can be emitted before the book in a single command.
	testdb.Require(t, write(t, repo, s, &state.Delta{Records: []core.Record{member, book}}))
	return f
}

func (f fixture) record(kind, id string, data core.Data) core.Record {
	if id == "" {
		id = core.NewID()
	}
	return core.Record{Key: core.Key{Kind: kind, ID: id}, BookID: f.BookID,
		Version: 1, Data: core.Clone(data), CreatedAt: f.Now, UpdatedAt: f.Now, By: f.member}
}

func (f fixture) group() *state.Group {
	return &state.Group{ID: core.NewID(), BookID: f.BookID, UserID: f.UserID, MemberID: f.member,
		Via: core.Web, Status: "applied", CreatedAt: f.Now, UpdatedAt: f.Now}
}

func write(t *testing.T, repo state.Repository, s state.Scope, d *state.Delta) error {
	t.Helper()
	return repo.Run(t.Context(), s, func(*state.Image) (*state.Delta, error) {
		return d, nil
	})
}

func read(t *testing.T, repo state.Repository, s state.Scope) *state.Image {
	t.Helper()
	s.Write = false
	var result *state.Image
	err := repo.Run(t.Context(), s, func(img *state.Image) (*state.Delta, error) {
		result = img
		return nil, nil
	})
	testdb.Require(t, err)
	return result
}
