//go:build integration

package contract_test

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestAttachmentWriteFailureRollsBackReservationAndFile(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	before := s.call(t, a, "listChanges", book, "", 200).body
	_, err := s.pool.Exec(t.Context(), "ALTER TABLE tp_attachments ADD CONSTRAINT test_attachment_failure CHECK(false)")
	testdb.Require(t, err)
	s.logs.Reset()
	r := b4PNG(t).send(t, s, a, "uploadAttachment", book, 500)
	restDiagnostic(t, s, a, book, r, object{"modules": []any{"attachments", "changes", "storage"}, "steps": []any{"commit upload", "write book", "insert entity"}, "sqlstate": "23514", "db_message": "check violation"}, s.dir)
	var empty bool
	testdb.Require(t, s.pool.QueryRow(t.Context(), "SELECT NOT EXISTS(SELECT FROM tp_file_objects) AND NOT EXISTS(SELECT FROM tp_attachments)").Scan(&empty))
	if !empty {
		t.Fatal("failed commit left a file registration")
	}
	b4Objects(t, s, 0)
	wantFields(t, s.call(t, a, "listChanges", book, "", 200).body, before)
}

func TestAttachmentMissingObjectOnlyLogsAfterAuthorization(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	peer, _ := itineraryPeer(t, s, a, book)
	row := b4PNG(t).send(t, s, a, "uploadAttachment", book, 201)
	id := textField(t, row.body, "id")
	key := b4Objects(t, s, 1)[0].Name()
	testdb.Require(t, s.store.Delete(t.Context(), key))
	s.logs.Reset()
	wantProblem(t, s.call(t, peer, "getAttachmentContent", book+"/"+id, "", 404), "not_found", nil)
	r := s.call(t, a, "getAttachmentContent", book+"/"+id, "", 500)
	restDiagnostic(t, s, a, book, r, object{"modules": []any{"attachments", "attachments"}, "steps": []any{"load file", "read object"}, "reason": "file not found"}, s.dir, id, key, peer.token)
	if r.header.Get("Content-Disposition") != "" {
		t.Fatal("committed download headers before verification")
	}
}

func TestMCPAttachmentCorruptionDoesNotReturnPartialPreview(t *testing.T) {
	v := visit(t)
	f := b4PNG(t).send(t, v.site, v.owner, "uploadAttachment", v.book, 201)
	id := textField(t, f.body, "id")
	key := b4Objects(t, v.site, 1)[0].Name()
	testdb.Require(t, v.store.Delete(t.Context(), key))
	testdb.Require(t, v.store.Put(t.Context(), key, []byte("星原")))
	problem := v.tool(t, "get_attachment", object{"book_id": v.book, "attachment_id": id}, "internal")
	wantFields(t, obj(t, problem["error"]), object{"message": "internal error", "details": object{}})
	v.local.Close()
	checkErrorLog(t, v.site, "", object{"operation": "handle tool", "modules": []any{"mcp", "attachments"}, "steps": []any{"call get_attachment", "verify file"}, "reason": "invalid argument"}, v.access, v.refresh, v.dir, v.owner.token, v.owner.csrf, id, key, v.book)
}
