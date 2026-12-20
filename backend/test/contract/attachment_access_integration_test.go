//go:build integration

package contract_test

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func b4FileInput(t *testing.T, dst object) string {
	t.Helper()
	return ledgerInput(t, object{"target": dst})
}

func TestB4HTTPSessionCSRFAndCrossBookIsolation(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	outside := s.login(t, "团团")
	other := s.call(t, outside, "createBook", "", exampleBook, 201)
	s.call(t, outside, "getBook", textField(t, other.body, "id"), "", 200)
	item := s.call(t, a, "createItem", book, itineraryItem, 201)
	dst := b4Target("item", textField(t, item.body, "id"))
	form := b4PNG(t)
	pending := form.send(t, s, a, "uploadAttachment", book, 201)
	inbox := book + "/" + textField(t, pending.body, "id")
	// Use a shared object for all three reads and for deletion. A private
	// record could mask a missing book membership check.
	form.target = dst
	visible := form.send(t, s, a, "uploadAttachment", book, 201)
	shared := book + "/" + textField(t, visible.body, "id")
	for _, q := range []identityRequest{
		{"listInbox", book, "", ""}, {"getAttachment", shared, "", ""},
		{"getAttachmentContent", shared, "", ""}, {"getAttachmentThumbnail", shared, "", ""},
		{"fileAttachment", inbox, b4FileInput(t, dst), `"1"`}, {"deleteAttachment", shared, "", `"1"`},
	} {
		q.checkAccess(t, s, a, outside)
		if q.version != "" {
			wantInvalid(t, s.call(t, a, q.op, q.ids, q.body, 400), "If-Match")
		}
	}
	for op, f := range map[string]b4Form{"uploadAttachment": form, "addPhoto": b4Photo(t, "day", "2026-12-01")} {
		t.Run(op, func(t *testing.T) {
			wantProblem(t, f.send(t, s, browser{csrf: a.csrf}, op, book, 401), "unauthenticated", nil)
			wantProblem(t, f.send(t, s, browser{token: a.token}, op, book, 403), "forbidden", nil)
			for _, target := range []string{book, core.NewID()} {
				wantProblem(t, f.send(t, s, outside, op, target, 404), "not_found", nil)
			}
			f.send(t, s, a, op, book, 201)
		})
	}
	wantFields(t, s.call(t, a, "getAttachment", shared, "", 200).body, visible.body)
	s.call(t, a, "fileAttachment", inbox, b4FileInput(t, dst), 200, "If-Match", `"1"`)
	s.call(t, a, "deleteAttachment", shared, "", 204, "If-Match", `"1"`)
}

func TestB4HTTPArchivedBookAllowsOnlyReads(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	item := s.call(t, a, "createItem", book, itineraryItem, 201)
	dst := b4Target("item", textField(t, item.body, "id"))
	form := b4PNG(t)
	created := form.send(t, s, a, "uploadAttachment", book, 201)
	path := book + "/" + textField(t, created.body, "id")
	s.call(t, a, "archiveBook", book, "", 200, "If-Match", `"1"`)
	for _, op := range []string{"getAttachment", "getAttachmentContent", "getAttachmentThumbnail"} {
		s.call(t, a, op, path, "", 200)
	}
	wantFields(t, rowsOf(t, s.call(t, a, "listInbox", book, "", 200).body, "items", 1)[0], created.body)
	wantProblem(t, form.send(t, s, a, "uploadAttachment", book, 409), "book_archived", nil)
	wantProblem(t, b4Photo(t, "book", book).send(t, s, a, "addPhoto", book, 409), "book_archived", nil)
	wantProblem(t, s.call(t, a, "fileAttachment", path, b4FileInput(t, dst), 409, "If-Match", `"1"`), "book_archived", nil)
	wantProblem(t, s.call(t, a, "deleteAttachment", path, "", 409, "If-Match", `"1"`), "book_archived", nil)
	b4Objects(t, s, 1)
}

func b4Hidden(t *testing.T, s *site, viewer browser, path, fileBody string, version int) {
	t.Helper()
	for _, op := range []string{"getAttachment", "getAttachmentContent", "getAttachmentThumbnail"} {
		r := s.call(t, viewer, op, path, "", 404)
		wantProblem(t, r, "not_found", nil)
		if r.header.Get("Content-Disposition") != "" {
			t.Fatalf("undisclosed attachment returned download metadata via %s", op)
		}
	}
	// Neither the current version nor a stale one may disclose the record
	// through a conflict payload or an already-filed rule.
	for _, n := range []int{version, version - 1} {
		match := fmt.Sprintf(`"%d"`, n)
		wantProblem(t, s.call(t, viewer, "fileAttachment", path, fileBody, 404, "If-Match", match), "not_found", nil)
		wantProblem(t, s.call(t, viewer, "deleteAttachment", path, "", 404, "If-Match", match), "not_found", nil)
	}
}

func b4VisiblePNG(t *testing.T, s *site, viewer browser, book string, record object) {
	t.Helper()
	path := book + "/" + textField(t, record, "id")
	wantFields(t, s.call(t, viewer, "getAttachment", path, "", 200).body, record)
	data := b4Download(t, s, viewer, path, "getAttachmentContent", "image/png", `inline; filename="image.png"`)
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds() != image.Rect(0, 0, 8, 4) {
		t.Fatal("expected a decodable 8x4 PNG")
	}
	thumb, err := jpeg.Decode(bytes.NewReader(b4Thumb(t, s, viewer, path)))
	if err != nil || thumb.Bounds() != img.Bounds() {
		t.Fatal("expected a matching 8x4 JPEG thumbnail")
	}
}

func TestB4HTTPForeignTargetsAndFilesInAnotherJoinedBook(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	other := textField(t, s.call(t, a, "createBook", "", exampleBook, 201).body, "id")
	item := s.call(t, a, "createItem", book, itineraryItem, 201)
	foreignItem := textField(t, s.call(t, a, "createItem", other, itineraryItem, 201).body, "id")
	file := b4PNG(t)
	here := file.send(t, s, a, "uploadAttachment", book, 201)
	there := file.send(t, s, a, "uploadAttachment", other, 201)
	path := book + "/" + textField(t, here.body, "id")
	in := b4FileInput(t, b4Target("item", textField(t, item.body, "id")))
	b4Hidden(t, s, a, book+"/"+textField(t, there.body, "id"), in, 1)
	file.target = b4Target("item", foreignItem)
	wantProblem(t, file.send(t, s, a, "uploadAttachment", book, 404), "not_found", nil)
	wantProblem(t, s.call(t, a, "fileAttachment", path, b4FileInput(t, file.target), 404, "If-Match", `"1"`), "not_found", nil)
	for kind, id := range map[string]string{"book": other, "item": foreignItem, "day": "2026-12-06"} {
		wantProblem(t, b4Photo(t, kind, id).send(t, s, a, "addPhoto", book, 404), "not_found", nil)
	}
	b4VisiblePNG(t, s, a, book, here.body)
	b4VisiblePNG(t, s, a, other, there.body)
	b4Objects(t, s, 2)
}

// Check all three projections using the caller's live data. Inbox pages are
// newest first. One reminder points to the newest upload in this book.
func b4Inbox(t *testing.T, s *site, who browser, book string, expected ...object) {
	t.Helper()
	page := s.call(t, who, "listInbox", book, "", 200).body
	wantFields(t, page, object{"next_cursor": nil})
	var ids []string
	records := rowsOf(t, page, "items", len(expected))
	for i, want := range expected {
		wantFields(t, records[i], want)
		ids = append(ids, textField(t, records[i], "id"))
	}
	counts := obj(t, s.call(t, who, "getBook", book, "", 200).body["counts"])
	wantFields(t, counts, object{"inbox": len(ids)})
	var alerts []object
	if len(ids) > 0 {
		alerts = append(alerts, object{
			"kind": "inbox_pending", "count": float64(len(ids)), "subject": nil, "date": nil, "actor_member_id": nil,
			"target": object{"book_id": book, "type": "attachment", "id": ids[0]},
		})
	}
	wantAttention(t, s, who, alerts...)
}

func TestB4HTTPInboxFilteringPrecedesPaginationAndReminders(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, book)
	form := b4PNG(t)
	form.taken = "2026-12-03T09:00:00Z"
	old := form.send(t, s, a, "uploadAttachment", book, 201)
	peer := form.send(t, s, b, "uploadAttachment", book, 201)
	form.taken = "2026-12-01T09:00:00Z"
	recent := form.send(t, s, a, "uploadAttachment", book, 201)
	b4Inbox(t, s, a, book, recent.body, old.body)
	b4Inbox(t, s, b, book, peer.body)
	b4Objects(t, s, 1)
	first := s.call(t, a, "listInbox", book+"?limit=1", "", 200).body
	wantFields(t, rowsOf(t, first, "items", 1)[0], recent.body)
	cursor := textField(t, first, "next_cursor")
	tail := s.call(t, a, "listInbox", book+"?limit=1&cursor="+cursor, "", 200).body
	wantFields(t, rowsOf(t, tail, "items", 1)[0], old.body)
	wantFields(t, tail, object{"next_cursor": nil})
	badPage := func(who browser, field, value string) {
		t.Helper()
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, s.request(t, who, "listInbox", book+"?"+field+"="+value, ""))
		s.queryError(t, w, field)
	}
	badPage(b, "cursor", cursor)
	badPage(b, "cursor", core.NewID())
	badPage(a, "limit", "101")
	s.call(t, a, "deleteAttachment", book+"/"+textField(t, recent.body, "id"), "", 204, "If-Match", `"1"`)
	badPage(a, "cursor", cursor)
	b4Inbox(t, s, a, book, old.body)
	b4Inbox(t, s, b, book, peer.body)
}

func TestB4HTTPFileAndUndoRecheckAccessAndConflicts(t *testing.T) {
	s, a, book, me := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, book)
	item := textField(t, s.call(t, a, "createItem", book, itineraryItem, 201).body, "id")
	target := b4Target("item", item)
	in := b4FileInput(t, target)
	file := b4PNG(t).send(t, s, a, "uploadAttachment", book, 201)
	id := textField(t, file.body, "id")
	path := book + "/" + id
	b4Hidden(t, s, b, path, in, 1)
	b4Hidden(t, s, b, book+"/"+core.NewID(), in, 1)
	wantHiddenGroup(t, s, b, book, file.header.Get("X-Change-Set"))
	wantProblem(t, s.call(t, a, "fileAttachment", path, in, 409, "If-Match", `"0"`), "version_conflict", object{"current": file.body})
	saved := s.call(t, a, "fileAttachment", path, in, 200, "If-Match", `"1"`, "Idempotency-Key", "file")
	wantReplay(t, saved, s.call(t, a, "fileAttachment", path, in, 200, "If-Match", `"1"`, "Idempotency-Key", "file"))
	wantFields(t, saved.body, object{
		"id": id, "version": 2, "role": "voucher", "target": target, "visibility": "book",
		"uploaded_by_member_id": me, "updated_by_member_id": me, "urls": file.body["urls"],
	})
	b4VisiblePNG(t, s, b, book, saved.body)
	wantProblem(t, s.call(t, b, "deleteAttachment", path, "", 409, "If-Match", `"1"`), "version_conflict", object{"current": saved.body})
	wantProblem(t, s.call(t, b, "fileAttachment", path, in, 409, "If-Match", `"1"`), "version_conflict", object{"current": saved.body})
	wantRule(t, s.call(t, b, "fileAttachment", path, in, 422, "If-Match", `"2"`), "attachment_already_filed")
	wantFields(t, s.call(t, b, "getItem", book+"/"+item, "", 200).body, object{"attachment_ids": []any{id}})
	b4Inbox(t, s, a, book)
	undo := s.call(t, a, "revertChangeSet", book+"/"+saved.header.Get("X-Change-Set"), "", 200)
	wantFields(t, rowsOf(t, undo.body, "results", 1)[0], object{"outcome": "reverted", "reason": nil})
	wantHiddenGroup(t, s, b, book, saved.header.Get("X-Change-Set"))
	wantHiddenGroup(t, s, b, book, undo.header.Get("X-Change-Set"))
	b4Hidden(t, s, b, path, in, 3)
	wantFields(t, s.call(t, b, "getItem", book+"/"+item, "", 200).body, object{"attachment_ids": []any{}})
	back := s.call(t, a, "getAttachment", path, "", 200).body
	wantFields(t, back, object{"id": id, "version": 3, "role": "inbox", "target": nil, "visibility": "private"})
	b4VisiblePNG(t, s, a, book, back)
	b4Inbox(t, s, a, book, back)
	b4Inbox(t, s, b, book)
}

func TestB4HTTPPrivateReceiptCannotBeReadOrTargetedByPeer(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, book)
	shared := s.call(t, b, "createExpense", book, ledgerExpense, 201)
	pub := b4Target("expense", textField(t, shared.body, "id"))
	body := b4FileInput(t, pub)
	form := b4PNG(t)
	peer := form.send(t, s, b, "uploadAttachment", book, 201)
	peerPath := book + "/" + textField(t, peer.body, "id")
	baseline := s.call(t, b, "listChanges", book, "", 200).body
	expense := textField(t, s.call(t, a, "createExpense", book, personalExpense, 201).body, "id")
	for _, target := range []string{core.NewID(), expense} {
		attempt := form
		attempt.target = b4Target("expense", target)
		wantProblem(t, attempt.send(t, s, b, "uploadAttachment", book, 404), "not_found", nil)
		wantProblem(t, s.call(t, b, "fileAttachment", peerPath, b4FileInput(t, attempt.target), 404, "If-Match", `"1"`), "not_found", nil)
	}
	file := form.send(t, s, a, "uploadAttachment", book, 201)
	form.target = b4Target("expense", expense)
	direct := form.send(t, s, a, "uploadAttachment", book, 201)
	path := book + "/" + textField(t, file.body, "id")
	filed := s.call(t, a, "fileAttachment", path, b4FileInput(t, form.target), 200, "If-Match", `"1"`)
	for i, r := range []reply{direct, filed} {
		wantFields(t, r.body, object{"version": i + 1, "role": "receipt", "visibility": "private", "target": form.target})
		b4VisiblePNG(t, s, a, book, r.body)
		b4Hidden(t, s, b, book+"/"+textField(t, r.body, "id"), body, i+1)
		wantHiddenGroup(t, s, b, book, r.header.Get("X-Change-Set"))
	}
	receipts := object{"attachment_ids": []any{file.body["id"], direct.body["id"]}}
	wantFields(t, s.call(t, a, "getExpense", book+"/"+expense, "", 200).body, receipts)
	wantHiddenExpense(t, s, b, book, expense)
	wantFields(t, s.call(t, b, "listChanges", book, "", 200).body, baseline)
	b4Inbox(t, s, a, book)
	b4Inbox(t, s, b, book, peer.body)
	public := s.call(t, b, "fileAttachment", peerPath, body, 200, "If-Match", `"1"`)
	wantFields(t, public.body, object{"role": "receipt", "visibility": "book", "target": pub})
	b4VisiblePNG(t, s, a, book, public.body)
	wantFields(t, rowsOf(t, s.call(t, b, "listExpenses", book, "", 200).body, "items", 1)[0],
		object{"id": shared.body["id"], "attachment_ids": []any{peer.body["id"]}})
	b4Objects(t, s, 1)
}

func TestB4HTTPPrivateTrashRestoresBytesInLastHour(t *testing.T) {
	s, a, book, me := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, book)
	created := b4PNG(t).send(t, s, a, "uploadAttachment", book, 201)
	id := textField(t, created.body, "id")
	path := book + "/" + id
	original := b4Download(t, s, a, path, "getAttachmentContent", "image/png", `inline; filename="image.png"`)
	thumb := b4Thumb(t, s, a, path)
	dropped := s.call(t, a, "deleteAttachment", path, "", 204, "If-Match", `"1"`)
	wantHiddenGroup(t, s, b, book, dropped.header.Get("X-Change-Set"))
	for _, op := range []string{"getAttachment", "getAttachmentContent", "getAttachmentThumbnail"} {
		wantProblem(t, s.call(t, a, op, path, "", 404), "not_found", nil)
	}
	b4Inbox(t, s, a, book)
	removed := rowsOf(t, s.call(t, a, "listTrash", book, "", 200).body, "items", 1)[0]
	wantFields(t, removed, object{"entity": "attachment", "entity_id": id, "deleted_by_member_id": me, "title": created.body["filename"]})
	deleted, err := time.Parse(time.RFC3339Nano, textField(t, removed, "deleted_at"))
	expires, expiryErr := time.Parse(time.RFC3339Nano, textField(t, removed, "expires_at"))
	if err != nil || expiryErr != nil || expires.Sub(deleted) != 720*time.Hour {
		t.Fatal("expected a 30-day attachment recovery window")
	}
	trash := textField(t, removed, "id")
	// Age the tombstone and its exact trash entry together, only in this
	// test's isolated schema. A mismatched timestamp also hides an entry.
	tag, err := s.pool.Exec(t.Context(), `WITH aged AS (
		UPDATE tp_attachments SET deleted_at = now() - interval '719 hours'
		WHERE book_id = $1 AND entity_key = $2 AND deleted_at IS NOT NULL
		RETURNING book_id, entity_key, version, deleted_at
	) UPDATE tp_trash AS t SET deleted_at = a.deleted_at, expires_at = a.deleted_at + interval '720 hours'
	FROM aged AS a WHERE t.book_id = a.book_id AND t.entity_key = a.entity_key
	AND t.kind = 'attachment' AND t.deleted_version = a.version`, book, id)
	testdb.Require(t, err)
	if tag.RowsAffected() != 1 {
		t.Fatal("expected one matching deletion")
	}
	rowsOf(t, s.call(t, b, "listTrash", book, "", 200).body, "items", 0)
	wantProblem(t, s.call(t, b, "listTrash", book+"?cursor="+trash, "", 404), "not_found", nil)
	wantProblem(t, s.call(t, b, "restoreTrashEntry", book+"/"+trash, "", 404), "not_found", nil)
	restored := s.call(t, a, "restoreTrashEntry", book+"/"+trash, "", 200)
	wantFields(t, restored.body, object{"id": id, "version": 3, "role": "inbox", "visibility": "private", "urls": created.body["urls"]})
	wantRule(t, s.call(t, a, "restoreTrashEntry", book+"/"+trash, "", 422), "already_exists")
	wantProblem(t, s.call(t, b, "restoreTrashEntry", book+"/"+trash, "", 404), "not_found", nil)
	rowsOf(t, s.call(t, a, "listTrash", book, "", 200).body, "items", 0)
	b4Inbox(t, s, a, book, restored.body)
	if !bytes.Equal(original, b4Download(t, s, a, path, "getAttachmentContent", "image/png", `inline; filename="image.png"`)) ||
		!bytes.Equal(thumb, b4Thumb(t, s, a, path)) {
		t.Fatal("recovered original or thumbnail differs")
	}
}

func TestB4HTTPPrivateFilesStayWithAccountWhenMemberReclaimed(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	b, member := itineraryPeer(t, s, a, book)
	c := s.login(t, "团团")
	token := openInvite(t, s, a, book)
	item := textField(t, s.call(t, a, "createItem", book, itineraryItem, 201).body, "id")
	expense := textField(t, s.call(t, b, "createExpense", book, personalExpense, 201).body, "id")
	f := b4PNG(t)
	private := f.send(t, s, b, "uploadAttachment", book, 201)
	f.target = b4Target("expense", expense)
	receipt := f.send(t, s, b, "uploadAttachment", book, 201)
	f.target = b4Target("item", item)
	shared := f.send(t, s, b, "uploadAttachment", book, 201)
	body := b4FileInput(t, f.target)
	b4VisiblePNG(t, s, b, book, shared.body)
	s.call(t, b, "unclaimMember", book+"/"+member, "", 200, "If-Match", `"1"`)
	b4Hidden(t, s, b, book+"/"+textField(t, shared.body, "id"), body, 1)
	wantProblem(t, s.call(t, b, "listInbox", book, "", 404), "not_found", nil)
	claim := ledgerInput(t, object{"member_id": member})
	wantFields(t, s.call(t, c, "acceptInvite", token, claim, 200).body, object{"member_id": member})
	b4VisiblePNG(t, s, c, book, shared.body)
	b4Inbox(t, s, c, book)
	for _, record := range []reply{private, receipt} {
		wantFields(t, record.body, object{"uploaded_by_member_id": member})
		b4Hidden(t, s, c, book+"/"+textField(t, record.body, "id"), body, 1)
		wantHiddenGroup(t, s, c, book, record.header.Get("X-Change-Set"))
	}
	rejoined := s.call(t, b, "acceptInvite", token, "", 201)
	if rejoined.body["member_id"] == member {
		t.Fatal("expected the original account to join with a different member ID")
	}
	b4Inbox(t, s, b, book, private.body)
	b4VisiblePNG(t, s, b, book, private.body)
	b4VisiblePNG(t, s, b, book, receipt.body)
}

func TestB4HTTPConcurrentFilingOnlyLinksWinningTarget(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	item := textField(t, s.call(t, a, "createItem", book, itineraryItem, 201).body, "id")
	booking := textField(t, s.call(t, a, "createBooking", book, itineraryBooking, 201).body, "id")
	file := b4PNG(t).send(t, s, a, "uploadAttachment", book, 201)
	id := textField(t, file.body, "id")
	path := book + "/" + id
	type attempt struct {
		target object
		w      *httptest.ResponseRecorder
	}
	start, done := make(chan struct{}), make(chan attempt, 2)
	for _, dst := range []object{b4Target("item", item), b4Target("booking", booking)} {
		r := s.request(t, a, "fileAttachment", path, b4FileInput(t, dst), "If-Match", `"1"`)
		go func() {
			<-start
			w := httptest.NewRecorder()
			s.handler.ServeHTTP(w, r)
			done <- attempt{dst, w}
		}()
	}
	close(start)
	winner, other := <-done, <-done
	if other.w.Code == 200 {
		winner, other = other, winner
	}
	saved := s.check(t, "fileAttachment", winner.w, 200)
	wantFields(t, saved.body, object{"id": id, "version": 2, "target": winner.target, "role": "voucher"})
	wantProblem(t, s.check(t, "fileAttachment", other.w, 409), "version_conflict", object{"current": saved.body})
	wantFields(t, s.call(t, a, "getAttachment", path, "", 200).body, saved.body)
	itemRow := s.call(t, a, "getItem", book+"/"+item, "", 200).body
	bookingRow := rowsOf(t, s.call(t, a, "listBookings", book, "", 200).body, "items", 1)[0]
	linked := object{"attachment_ids": []any{id}}
	if winner.target["type"] == "booking" {
		wantFields(t, bookingRow, linked)
		wantFields(t, itemRow, object{"attachment_ids": []any{}})
	} else {
		wantFields(t, itemRow, linked)
		if _, ok := bookingRow["attachment_ids"]; ok {
			t.Fatal("losing booking gained a voucher")
		}
	}
	b4Inbox(t, s, a, book)
}

func TestB4HTTPDeletingItemMovesBothFilesToTrashAndUndoRestoresSelection(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, book)
	item := textField(t, s.call(t, a, "createItem", book, itineraryItem, 201).body, "id")
	path := book + "/" + item
	f := b4PNG(t)
	f.target = b4Target("item", item)
	ticket := f.send(t, s, a, "uploadAttachment", book, 201)
	photo := b4Photo(t, "item", item).send(t, s, b, "addPhoto", book, 201)
	cover := ledgerInput(t, object{"cover_photo_id": photo.body["id"]})
	s.call(t, b, "patchItem", path, cover, 200, "If-Match", `"1"`)
	removed := s.call(t, a, "deleteItem", path, "", 204, "If-Match", `"2"`)
	wantProblem(t, s.call(t, b, "getItem", path, "", 404), "not_found", nil)
	entries := rowsOf(t, s.call(t, b, "listTrash", book, "", 200).body, "items", 3)
	files := map[string]bool{}
	for _, entry := range entries {
		if entry["entity"] != "attachment" {
			wantFields(t, entry, object{"entity": "item", "entity_id": item})
			continue
		}
		id := textField(t, entry, "entity_id")
		files[id] = true
		for _, op := range []string{"getAttachment", "getAttachmentContent", "getAttachmentThumbnail"} {
			wantProblem(t, s.call(t, b, op, book+"/"+id, "", 404), "not_found", nil)
		}
		wantProblem(t, s.call(t, b, "restoreTrashEntry", book+"/"+textField(t, entry, "id"), "", 404), "not_found", nil)
	}
	if !files[textField(t, ticket.body, "id")] || !files[textField(t, photo.body, "id")] {
		t.Fatal("item deletion did not trash both the photo and the voucher")
	}
	undo := s.call(t, b, "revertChangeSet", book+"/"+removed.header.Get("X-Change-Set"), "", 200)
	for _, op := range rowsOf(t, undo.body, "results", 4) {
		wantFields(t, op, object{"outcome": "reverted", "reason": nil})
	}
	wantFields(t, s.call(t, a, "getItem", path, "", 200).body, object{
		"attachment_ids": []any{ticket.body["id"]}, "photo_ids": []any{photo.body["id"]}, "cover_photo_id": photo.body["id"],
	})
	for _, row := range []reply{ticket, photo} {
		s.call(t, a, "getAttachmentContent", book+"/"+textField(t, row.body, "id"), "", 200)
	}
	rowsOf(t, s.call(t, b, "listTrash", book, "", 200).body, "items", 0)
}

func TestB6AttentionFiltersByAuthorizedBookBeforePaginationAndCountsOnlyMyInbox(t *testing.T) {
	s, owner, first, _ := newItinerary(t)
	peer, _ := itineraryPeer(t, s, owner, first)
	second := textField(t, s.call(t, owner, "createBook", "", exampleBook, 201).body, "id")
	form := b4PNG(t)
	upload := func(who browser, book string) string {
		t.Helper()
		return textField(t, form.send(t, s, who, "uploadAttachment", book, 201).body, "id")
	}
	upload(owner, first)
	latest := upload(owner, first)
	third := upload(owner, second)
	other := upload(peer, first)
	check := func(who browser, book, id string, count int) {
		t.Helper()
		page := s.call(t, who, "listAttention", "?limit=1&book_id="+book, "", 200).body
		wantFields(t, page, object{"next_cursor": nil})
		wantFields(t, rowsOf(t, page, "items", 1)[0], object{"kind": "inbox_pending", "count": count,
			"target": object{"type": "attachment", "id": id, "book_id": book}})
	}
	check(owner, first, latest, 2)
	check(owner, second, third, 1)
	check(peer, first, other, 1)
	page := s.call(t, owner, "listAttention", "?limit=1", "", 200).body
	row := rowsOf(t, page, "items", 1)[0]
	firstID := textField(t, obj(t, row["target"]), "book_id")
	cursor := textField(t, page, "next_cursor")
	next := s.call(t, owner, "listAttention", "?cursor="+cursor, "", 200).body
	nextID := textField(t, obj(t, rowsOf(t, next, "items", 1)[0]["target"]), "book_id")
	if firstID == nextID || next["next_cursor"] != nil {
		t.Fatal("cross-book page did not advance by one aggregate")
	}
	badQuery := func(q, key string) {
		t.Helper()
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, s.request(t, owner, "listAttention", q, ""))
		s.queryError(t, w, key)
	}
	badQuery("?cursor="+cursor+"&book_id="+nextID, "cursor")
	for _, bad := range []string{"", "invalid", first + "&book_id=" + first} {
		badQuery("?book_id="+bad, "book_id")
	}
	for _, hidden := range []string{second, core.NewID()} {
		wantProblem(t, s.call(t, peer, "listAttention", "?book_id="+hidden, "", 404), "not_found", nil)
	}
	s.call(t, owner, "requestBookDeletion", second, "", 200, "If-Match", `"1"`)
	wantProblem(t, s.call(t, owner, "listAttention", "?book_id="+second, "", 404), "not_found", nil)
	check(owner, first, latest, 2)
	t.Log("owner inbox counts 2 and 1 in two books, peer count 1, deleted and inaccessible books returned 404")
}
