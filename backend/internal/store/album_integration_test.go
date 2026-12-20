//go:build integration

package store

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/migrations"
)

// Exercise the SQL itself as well as the independent migration-chain tests.
// Find the album pair by name so the assertions survive renumbering.
func TestAlbumSQLRoundTrip(t *testing.T) {
	pool := testPool(t)
	ctx := t.Context()
	files, err := fs.Glob(migrations.Files, "*.up.sql")
	requireDBSuccess(t, err)
	apply := func(file string) {
		t.Helper()
		sql, readErr := migrations.Files.ReadFile(file)
		requireDBSuccess(t, readErr)
		_, execErr := pool.Exec(ctx, string(sql))
		requireDBSuccess(t, execErr)
	}
	var up string
	for _, file := range files {
		apply(file)
		if strings.HasSuffix(file, "_album.up.sql") {
			up = file
			break
		}
	}
	if up == "" {
		t.Fatal("missing album migration")
	}
	check := func(want bool) {
		t.Helper()
		for _, name := range []string{"album_photos", "album_activity", "album_cleanup", "album_usage", "album_downloads", "album_leases"} {
			var present bool
			requireDBSuccess(t, pool.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", name).Scan(&present))
			if present != want {
				t.Fatalf("table %s present = %v, want %v", name, present, want)
			}
		}
	}
	check(true)
	apply(strings.TrimSuffix(up, ".up.sql") + ".down.sql")
	check(false)
	apply(up)
	check(true)
	assertRollbackProtected := func() {
		t.Helper()
		sql, readErr := migrations.Files.ReadFile(strings.TrimSuffix(up, ".up.sql") + ".down.sql")
		requireDBSuccess(t, readErr)
		_, downErr := pool.Exec(ctx, string(sql))
		requireSQLState(t, downErr, "23514")
		check(true)
	}
	const seed = `INSERT INTO tp_books (book_id, kind, entity_key, version, data, created_at, updated_at, updated_by_member_id)
		VALUES ($1::uuid, 'book', $1::uuid::text, 1, '{}', now(), now(), $1)`
	const book = "0195f000-0000-7000-8000-000000000001"
	_, err = pool.Exec(ctx, seed, book)
	requireDBSuccess(t, err)
	const insert = `INSERT INTO album_photos (id, book_id, uploaded_by_member_id, uploaded_by_user_id,
		updated_by_member_id, filename, size, sha256)
		VALUES (gen_random_uuid(), $1, $2, $2, $2, $3, 1, repeat('a', 64))`
	for _, name := range []string{"../雾川.jpg", "雾川\u202E.jpg", "星原\U000E0001.png", "雾川\u200B.raw"} {
		_, err = pool.Exec(ctx, insert, book, book, name)
		requireSQLState(t, err, "23514")
	}
	_, err = pool.Exec(ctx, insert, book, book, "雾川.jpg")
	requireDBSuccess(t, err)
	_, err = pool.Exec(ctx, insert, book, book, "星原.jpg")
	requireSQLState(t, err, "23505")
	_, err = pool.Exec(ctx, insert, book, "0195f000-0000-7000-8000-000000000002", "星原.jpg")
	requireDBSuccess(t, err)
	assertRollbackProtected()
	var used int64
	requireDBSuccess(t, pool.QueryRow(ctx, "SELECT used_bytes FROM album_usage WHERE book_id=$1", book).Scan(&used))
	if used != 2 {
		t.Fatalf("reserved %d bytes, want 2", used)
	}
	_, err = pool.Exec(ctx, "DELETE FROM album_photos WHERE book_id=$1 AND uploaded_by_user_id=$1", book)
	requireDBSuccess(t, err)
	requireDBSuccess(t, pool.QueryRow(ctx, "SELECT used_bytes FROM album_usage WHERE book_id=$1", book).Scan(&used))
	if used != 1 {
		t.Fatalf("reserved %d after cancellation, want 1", used)
	}
	_, err = pool.Exec(ctx, "DELETE FROM tp_books WHERE book_id=$1", book)
	requireDBSuccess(t, err)
	var queued int
	requireDBSuccess(t, pool.QueryRow(ctx, "SELECT count(*) FROM album_cleanup WHERE book_id=$1", book).Scan(&queued))
	assertRollbackProtected()
	if queued != 2 {
		t.Fatalf("queued %d objects after book purge, want 2", queued)
	}
}
