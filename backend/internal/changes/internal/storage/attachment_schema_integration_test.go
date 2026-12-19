//go:build integration

package storage

import (
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/store"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestFileMigrationRefusesToLoseUncollectedObjects(t *testing.T) {
	pool := testdb.New(t)
	f := newBook(t, New(pool))
	ctx := t.Context()
	key := core.NewID()
	const sql = `INSERT INTO tp_file_objects (id,book_id,digest,status,created_at) VALUES ($1,$2,$3,$4,$5)`
	_, err := pool.Exec(ctx, sql, key, f.BookID, strings.Repeat("a", 63), "writing", f.Now)
	wantSQLState(t, err, "23514")
	_, err = pool.Exec(ctx, sql, key, f.BookID, strings.Repeat("a", 64), "lost", f.Now)
	wantSQLState(t, err, "23514")
	_, err = pool.Exec(ctx, sql, key, f.BookID, strings.Repeat("a", 64), "deleting", f.Now)
	testdb.Require(t, err)
	downgradeTo(t, pool, 10)
	err = store.Migrate(ctx, pool, "down")
	wantConstraint(t, err, "23514", "tp_files_rollback_objects")
	countRows(t, pool, "SELECT count(*) FROM tp_file_objects WHERE status='deleting'", 1)
}

func TestAttachmentPartitionRejectsMixedVisibilityAndPhotoPDF(t *testing.T) {
	pool := testdb.New(t)
	f := newBook(t, New(pool))
	inbox := core.Data{"_object": core.NewID(), "_digest": strings.Repeat("4", 64), "mime": "image/jpeg", "size": 64, "visibility": "private", "role": "inbox", "target": nil}
	put := func(d core.Data, user any) error {
		_, err := pool.Exec(t.Context(), `INSERT INTO tp_entities(book_id,kind,entity_key,version,data,created_at,updated_at,updated_by_member_id,private_to)
 VALUES ($1,'attachment',$2,1,$3,$4,$4,$5,$6)`, f.BookID, core.NewID(), d, f.Now, f.member, user)
		return err
	}
	testdb.Require(t, put(inbox, f.UserID))
	wantConstraint(t, put(inbox, nil), "23514", "tp_attachments_role")
	for k, v := range (core.Data{"mime": "text/plain", "size": 20971521, "_object": nil, "_digest": nil}) {
		bad := core.Clone(inbox)
		bad[k] = v
		wantConstraint(t, put(bad, f.UserID), "23514", "tp_attachments_object")
	}
	photo := core.Clone(inbox)
	photo["visibility"], photo["role"], photo["target"] = "book", "photo", core.Data{"type": "book", "id": f.BookID}
	photo["photo"] = core.Data{"source_name": "雾川", "author": "小禾", "license": "CC0", "source_url": "https://example.org/", "origin": "own"}
	testdb.Require(t, put(photo, nil))
	photo["mime"] = "application/pdf"
	wantConstraint(t, put(photo, nil), "23514", "tp_attachments_role")
	downgradeTo(t, pool, 10)
	wantConstraint(t, store.Migrate(t.Context(), pool, "down"), "23514", "tp_files_rollback_entities")
	countRows(t, pool, "SELECT count(*) FROM tp_attachments", 2)
}
