//go:build integration

package storage

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestInviteLookupAndDeletedBookListing(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	ctx := t.Context()
	digest := core.NewID()
	invite := f.record("invite", f.BookID, core.Data{"_digest": digest, "enabled": false})
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{invite}}))
	_, err := repo.InviteBook(ctx, digest)
	wantMissing(t, err)
	invite.Version, invite.Data["enabled"] = 2, true
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{invite}}))
	got, err := repo.InviteBook(ctx, digest)
	testdb.Require(t, err)
	if got != f.BookID {
		t.Fatal("enabled invitation did not resolve its book")
	}
	_, err = repo.InviteBook(ctx, core.NewID())
	wantMissing(t, err)
	book := read(t, repo, f.Scope).Records[core.Key{Kind: "book", ID: f.BookID}]
	for _, age := range []time.Duration{6 * 24 * time.Hour, 8 * 24 * time.Hour} {
		deleted := f.Now.Add(-age)
		book.Version++
		book.DeletedAt = &deleted
		testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{book}}))
		_, err = repo.InviteBook(ctx, digest)
		wantMissing(t, err)
		ids, listErr := repo.BookIDs(ctx, f.UserID)
		testdb.Require(t, listErr)
		if slices.Contains(ids, f.BookID) != (age < 7*24*time.Hour) {
			t.Fatal("deleted book listing ignored the seven-day recovery period")
		}
	}
}

func TestPurgeAtSevenDaysCascadesOnlyWithinDeletedBook(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f, kept := newBook(t, repo), newBook(t, repo)
	book := read(t, repo, f.Scope).Records[core.Key{Kind: "book", ID: f.BookID}]
	removed := book
	removed.Version, removed.DeletedAt = 2, &f.Now
	g := f.group()
	operation(g, "delete", &book, removed)
	child := f.record("booking", "", core.Data{"title": "雾川"})
	child.DeletedAt = &f.Now
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{
		Records: []core.Record{removed, child}, Groups: []*state.Group{g}, Ops: g.Ops,
		AddTrash: []state.Trash{trashFor(child)},
	}))
	expires := f.Now.Add(7 * 24 * time.Hour)
	purgeCount(t, repo, expires.Add(-time.Microsecond), 0)
	countRows(t, pool, "SELECT count(*) FROM tp_entities WHERE book_id=$1", 3, f.BookID)
	purgeCount(t, repo, expires, 1)
	countRows(t, pool, "SELECT count(*) FROM tp_entities WHERE book_id=$1", 0, f.BookID)
	countRows(t, pool, "SELECT count(*) FROM tp_trash", 0)
	countRows(t, pool, "SELECT count(*) FROM tp_change_sets", 0)
	countRows(t, pool, "SELECT count(*) FROM tp_operations", 0)
	if len(read(t, repo, kept.Scope).Records) != 2 {
		t.Fatal("cleanup crossed book boundaries")
	}
	purgeCount(t, repo, expires, 0)
}

func TestPurgeAtThirtyDaysRetainsLiveRecordsAndHistory(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	f.History = true
	item := f.record("item", "", core.Data{"title": "雾川"})
	g := f.group()
	operation(g, "create", nil, item)
	deleted := item
	deleted.Version, deleted.DeletedAt = 2, &f.Now
	operation(g, "delete", &item, deleted)
	trash := trashFor(deleted)
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{
		Records: []core.Record{item, deleted}, Groups: []*state.Group{g}, Ops: g.Ops,
		AddTrash: []state.Trash{trash},
	}))
	purgeCount(t, repo, trash.ExpiresAt.Add(-time.Microsecond), 0)
	if img := read(t, repo, f.Scope); len(img.Records) != 3 || len(img.Trash) != 1 {
		t.Fatal("tombstone expired before 30 days")
	}
	purgeCount(t, repo, trash.ExpiresAt, 1)
	img := read(t, repo, f.Scope)
	if len(img.Records) != 2 || len(img.Trash) != 0 || len(img.Groups) != 1 || len(img.Groups[g.ID].Ops) != 2 {
		t.Fatal("expired tombstone retained or operation history lost")
	}
}

func TestPurgeExpiresOnlyDueInfrastructure(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f := newBook(t, repo)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `INSERT INTO tp_users (id, provider, subject, display_name)
		VALUES ($1, 'dev', '1', '阿树')`, f.UserID)
	testdb.Require(t, err)
	for _, i := range []byte{0, 1} {
		expires := f.Now.Add(time.Duration(i) * time.Microsecond)
		digest := bytes.Repeat([]byte{i}, 32)
		_, err = pool.Exec(ctx, `INSERT INTO tp_sessions (token_hash, user_id, expires_at)
			VALUES ($1, $2, $3)`, digest, f.UserID, expires)
		testdb.Require(t, err)
		_, err = pool.Exec(ctx, `INSERT INTO tp_login_states (state_hash, browser_hash, verifier, expires_at)
			VALUES ($1, $1, $2, $3)`, digest, core.NewID(), expires)
		testdb.Require(t, err)
		_, err = pool.Exec(ctx, `INSERT INTO tp_app_codes (code_hash, user_id, client, redirect_uri, challenge, expires_at)
			VALUES ($1, $2, 'ios', 'org.example.app:/login/callback', $3, $4)`, digest, f.UserID, core.RandomToken(), expires)
		testdb.Require(t, err)
		_, err = pool.Exec(ctx, `INSERT INTO tp_app_sessions (id, token_hash, user_id, client, device_name, expires_at)
			VALUES ($1, $2, $3, 'ios', '示例设备', $4)`, core.NewID(), digest, f.UserID, expires)
		testdb.Require(t, err)
		s := f.Scope
		s.Now, s.Replay = expires.Add(-24*time.Hour), fingerprint()
		s.Replay.Key[0] = i
		testdb.Require(t, write(t, repo, s, &state.Delta{Memo: &state.Memo{Request: s.Replay.Request, Status: 204}}))
	}
	purgeCount(t, repo, f.Now, 5)
	countRows(t, pool, "SELECT count(*) FROM tp_app_codes WHERE expires_at > $1", 1, f.Now)
	countRows(t, pool, "SELECT count(*) FROM tp_app_sessions WHERE expires_at > $1", 1, f.Now)
	countRows(t, pool, "SELECT count(*) FROM tp_sessions WHERE expires_at > $1", 1, f.Now)
	countRows(t, pool, "SELECT count(*) FROM tp_login_states WHERE expires_at > $1", 1, f.Now)
	countRows(t, pool, "SELECT count(*) FROM tp_idempotency_keys WHERE expires_at > $1", 1, f.Now)
	purgeCount(t, repo, f.Now.Add(time.Microsecond), 5)
	countRows(t, pool, "SELECT count(*) FROM tp_users", 1)
}

func purgeCount(t *testing.T, repo state.Repository, now time.Time, expected int64) {
	t.Helper()
	n, err := repo.Purge(t.Context(), now)
	testdb.Require(t, err)
	if n != expected {
		t.Fatalf("purged %d rows, want %d", n, expected)
	}
}

func TestDeparturePreflightRequiresOriginalBindingFlagAndGracePeriod(t *testing.T) {
	repo := New(testdb.New(t))
	ctx := t.Context()
	f := newBook(t, repo)
	img := read(t, repo, f.Scope)
	book := img.Records[core.Key{Kind: "book", ID: f.BookID}]
	m := img.Records[core.Key{Kind: "member", ID: f.member}]
	previous := f.record("member", "", core.Data{"status": "left", "name": "小禾", "order": 2, "color": 1, "_user_id": core.NewID()})
	m.Version, m.Data["status"] = 2, "left"
	book.Version, book.DeletedAt, book.Data["_recover_member_id"] = 2, &f.Now, f.member
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{m, previous, book}}))
	for _, id := range []string{f.UserID, previous.Data.String("_user_id")} {
		ids, err := repo.BookIDs(ctx, id)
		testdb.Require(t, err)
		if slices.Contains(ids, f.BookID) != (id == f.UserID) {
			t.Fatal("wrong account can see deletion")
		}
	}
	deny := func(scope state.Scope) {
		t.Helper()
		err := repo.Run(ctx, scope, func(*state.Image) (*state.Delta, error) {
			t.Fatal("received book without recovery rights")
			return nil, nil
		})
		wantMissing(t, err)
	}
	s := f.Scope
	deny(s)
	s.Recovery = true
	s.UserID = previous.Data.String("_user_id")
	deny(s)
	s.UserID = f.UserID
	s.Now = f.Now.Add(168 * time.Hour)
	deny(s)
	s.Now = s.Now.Add(-time.Microsecond)
	if read(t, repo, s).Records[book.Key].DeletedAt == nil {
		t.Fatal("missing recoverable tombstone")
	}
	n, err := repo.Purge(ctx, f.Now.Add(168*time.Hour))
	testdb.Require(t, err)
	if n != 1 {
		t.Fatalf("purged %d books, want 1", n)
	}
	deny(s)
}

func TestRecoveryIndexRequiresBothDeletionMarkerAndMatchingWriter(t *testing.T) {
	repo := New(testdb.New(t))
	for _, name := range []string{"ordinary deletion", "different writer", "live book"} {
		t.Run(name, func(t *testing.T) {
			f := newBook(t, repo)
			img := read(t, repo, f.Scope)
			b := img.Records[core.Key{Kind: "book", ID: f.BookID}]
			m := img.Records[core.Key{Kind: "member", ID: f.member}]
			m.Version, m.Data["status"] = 2, "left"
			b.Version, b.DeletedAt, b.Data["_recover_member_id"] = 2, &f.Now, m.ID
			switch name {
			case "ordinary deletion":
				delete(b.Data, "_recover_member_id")
			case "different writer":
				b.By = core.NewID()
			case "live book":
				b.DeletedAt = nil
			}
			testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{m, b}}))
			ids, err := repo.BookIDs(t.Context(), f.UserID)
			testdb.Require(t, err)
			if len(ids) > 0 {
				t.Fatal("unexpected recovery listing")
			}
			f.Recovery = true
			err = repo.Run(t.Context(), f.Scope, func(*state.Image) (*state.Delta, error) { t.Fatal("read without matching marker"); return nil, nil })
			wantMissing(t, err)
		})
	}
}
