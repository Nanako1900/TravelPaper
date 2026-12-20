//go:build integration

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"image"
	"image/png"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/blob"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/books"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

type cleanupBook struct {
	pool   *pgxpool.Pool
	engine *changes.Engine
	files  *attachments.Service
	req    changes.Request
	env    map[string]string
}

func newCleanupBook(t *testing.T) cleanupBook {
	t.Helper()
	// run opens a separate pool, so both pools need the same isolated search_path.
	dsn, pool := migrationDatabase(t)
	migrationLog(t, dsn, "up", 0)
	dir := filepath.Join(t.TempDir(), "objects")
	store, err := blob.OpenLocal(dir)
	testdb.Require(t, err)
	engine := changes.New(pool)
	books.Register(engine)
	attachments.Register(engine)
	actor, err := session.New(pool, "").DevelopmentAccount(t.Context(), account.Profile{
		Provider: "dev", Subject: "阿树", Name: "阿树",
	})
	testdb.Require(t, err)
	req := changes.Request{Actor: actor}
	book, err := engine.Execute(t.Context(), req, changes.Command{Name: "createBook", Input: core.Data{
		"title": "示例之旅", "start_date": "2026-12-01", "end_date": "2026-12-03",
		"timezone": "Asia/Tokyo", "local_currency": "JPY", "settle_currency": "CNY",
	}})
	testdb.Require(t, err)
	req.BookID = core.Object(book.Body).String("id")
	return cleanupBook{
		pool: pool, engine: engine, req: req,
		files: attachments.New(engine, store, slog.New(slog.DiscardHandler)),
		env:   map[string]string{"DATABASE_URL": dsn, "ATTACHMENT_STORAGE": "local", "ATTACHMENT_DIR": dir},
	}
}

func (b cleanupBook) get(k string) string { return b.env[k] }

type cleanupAttachment struct{ id, key, digest string }

func (b cleanupBook) upload(t *testing.T, width int) cleanupAttachment {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, width, 2))); err != nil {
		t.Fatal(err)
	}
	result, err := b.files.Upload(t.Context(), b.req, false, func() (attachments.Upload, error) {
		return attachments.Upload{Filename: "雾川.png", Declared: "image/png", Data: buf.Bytes()}, nil
	})
	testdb.Require(t, err)
	ref := cleanupAttachment{id: core.Object(result.Body).String("id")}
	testdb.Require(t, b.pool.QueryRow(t.Context(), `SELECT data->>'_object', data->>'_digest' FROM tp_attachments
		WHERE book_id=$1 AND entity_key=$2 AND deleted_at IS NULL`, b.req.BookID, ref.id).Scan(&ref.key, &ref.digest))
	return ref
}

func (b cleanupBook) trash(t *testing.T, ref cleanupAttachment, hours int) {
	t.Helper()
	version := int64(1)
	result, err := b.engine.Execute(t.Context(), b.req, changes.Command{
		Name: "deleteAttachment", Target: ref.id, Version: &version,
	})
	testdb.Require(t, err)
	if result.Status != 204 || result.GroupID == "" {
		t.Fatal("attachment deletion did not commit a change set")
	}
	b.age(t, ref, hours)
}

// Move both dates in the disposable schema by the same duration, preserving
// the actual retention interval written by the change engine.
func (b cleanupBook) age(t *testing.T, ref cleanupAttachment, hours int) {
	t.Helper()
	tag, err := b.pool.Exec(t.Context(), `WITH aged AS (
		UPDATE tp_attachments SET deleted_at=deleted_at-$3*interval '1 hour'
		WHERE book_id=$1 AND entity_key=$2 AND deleted_at IS NOT NULL RETURNING deleted_at
	) UPDATE tp_trash SET deleted_at=aged.deleted_at, expires_at=expires_at-$3*interval '1 hour'
		FROM aged WHERE book_id=$1 AND kind='attachment' AND entity_key=$2`, b.req.BookID, ref.id, hours)
	testdb.Require(t, err)
	if tag.RowsAffected() != 1 {
		t.Fatal("expected exactly one tombstone and matching trash entry")
	}
}

func (b cleanupBook) wantRemaining(t *testing.T, refs ...cleanupAttachment) {
	t.Helper()
	keys := make(map[string]string)
	for _, ref := range refs {
		var retained bool
		testdb.Require(t, b.pool.QueryRow(t.Context(), `SELECT EXISTS (
			SELECT FROM tp_attachments a JOIN tp_trash t USING (book_id,kind,entity_key,deleted_at)
			JOIN tp_file_objects o ON o.book_id=a.book_id AND o.id::text=a.data->>'_object'
			WHERE a.book_id=$1 AND a.entity_key=$2 AND o.id=$3 AND o.status='ready'
				AND o.digest=$4 AND a.data->>'_digest'=o.digest AND t.expires_at=t.deleted_at+interval '720 hours')`,
			b.req.BookID, ref.id, ref.key, ref.digest).Scan(&retained))
		if !retained {
			t.Fatal("expected the original attachment, 30-day trash entry and ready file registration")
		}
		keys[ref.key] = ref.digest
	}
	var records, trash, objects int
	testdb.Require(t, b.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM tp_attachments),
		(SELECT count(*) FROM tp_trash), (SELECT count(*) FROM tp_file_objects)`).Scan(&records, &trash, &objects))
	if records != len(refs) || trash != len(refs) || objects != len(keys) {
		t.Fatalf("attachments=%d trash=%d objects=%d, want %d references and %d objects", records, trash, objects, len(refs), len(keys))
	}
	dir := os.DirFS(b.get("ATTACHMENT_DIR"))
	entries, err := fs.ReadDir(dir, ".")
	if err != nil || len(entries) != len(keys) {
		t.Fatalf("found %d files, want %d (error %T)", len(entries), len(keys), err)
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || keys[entry.Name()] == "" {
			t.Fatal("unexpected file on disk")
		}
		raw, readErr := fs.ReadFile(dir, entry.Name())
		if readErr != nil {
			t.Fatal("cannot read retained file")
		}
		if _, unpackErr := object.Unpack(raw, keys[entry.Name()]); unpackErr != nil {
			t.Fatal("retained file failed verification")
		}
	}
}

func (b cleanupBook) cleanup(t *testing.T, wantExit int) {
	t.Helper()
	if code := run(t.Context(), []string{"cleanup"}, b.get, io.Discard); code != wantExit {
		t.Fatalf("cleanup exit code %d, want %d", code, wantExit)
	}
}

func TestB4CleanupCommandKeepsSharedFileUntilLastReferenceExpires(t *testing.T) {
	b := newCleanupBook(t)
	first, second := b.upload(t, 2), b.upload(t, 2)
	if first.id == second.id || first.key != second.key {
		t.Fatal("duplicate upload must create two references to one file")
	}
	b.trash(t, first, 720)
	b.trash(t, second, 719)
	b.wantRemaining(t, first, second)
	b.cleanup(t, 0)
	b.wantRemaining(t, second)
	b.age(t, second, 1)
	b.cleanup(t, 0)
	b.wantRemaining(t)
}

func TestB4CleanupCommandRetriesFailedFileDeletion(t *testing.T) {
	b := newCleanupBook(t)
	ref := b.upload(t, 2)
	b.trash(t, ref, 720)
	b.wantRemaining(t, ref)

	// A directory at the object's name causes a real deletion error without
	// relying on the test runner's user or its permission to ignore mode bits.
	root, err := os.OpenRoot(b.get("ATTACHMENT_DIR"))
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestResource(t, root)
	if err = root.Rename(ref.key, "saved"); err != nil {
		t.Fatal(err)
	}
	if err = root.Mkdir(ref.key, 0o700); err != nil {
		t.Fatal(err)
	}
	b.cleanup(t, 1)
	var retry bool
	testdb.Require(t, b.pool.QueryRow(t.Context(), `SELECT status='deleting'
		AND NOT EXISTS (SELECT FROM tp_attachments) AND NOT EXISTS (SELECT FROM tp_trash)
		FROM tp_file_objects WHERE id=$1`, ref.key).Scan(&retry))
	if !retry {
		t.Fatal("failed deletion must leave only a retryable file registration")
	}
	if err = root.Remove(ref.key); err != nil {
		t.Fatal(err)
	}
	if err = root.Rename("saved", ref.key); err != nil {
		t.Fatal(err)
	}
	b.cleanup(t, 0)
	b.wantRemaining(t)
}

func TestB4StartupRemovesOnlyExpiredAttachmentFiles(t *testing.T) {
	b := newCleanupBook(t)
	expired, retained := b.upload(t, 2), b.upload(t, 3)
	b.trash(t, expired, 720)
	b.trash(t, retained, 719)
	b.wantRemaining(t, expired, retained)

	// The server requires a nonzero loopback port in development mode.
	var lc net.ListenConfig
	listener, err := lc.Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	b.env["LISTEN_ADDR"] = listener.Addr().String()
	closeTestResource(t, listener)
	b.env["AUTH_MODE"], b.env["ENVIRONMENT"] = "dev", "test"
	b.env["SESSION_SECRET"] = rand.Text() + rand.Text()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	done := make(chan struct{})
	var code int
	go func() { defer close(done); code = run(ctx, nil, b.get, io.Discard) }()
	defer func() {
		cancel()
		<-done
		if code != 0 {
			t.Errorf("server exit code %d, want 0", code)
		}
	}()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-done:
			t.Fatal("server exited before startup cleanup completed")
		case <-tick.C:
		}
		var gone bool
		err = b.pool.QueryRow(ctx, `SELECT NOT EXISTS (SELECT FROM tp_file_objects WHERE id=$1)`, expired.key).Scan(&gone)
		if ctx.Err() != nil {
			t.Fatal("startup cleanup did not reclaim the expired object")
		}
		testdb.Require(t, err)
		if gone {
			b.wantRemaining(t, retained)
			return
		}
	}
}
