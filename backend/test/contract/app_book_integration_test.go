//go:build integration

package contract_test

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNativeOneRestoreWrites31ChangesAsPerson(t *testing.T) {
	s := nativeDevSite(t)
	token := s.nativeDev(t, "阿树", "设备一")
	book := s.native(t, token, "createBook", "", exampleBook, 201)
	id := textField(t, book.body, "id")
	snap := s.native(t, token, "createSnapshot", id, `{"name":"示例之旅"}`, 201)
	first := s.native(t, token, "createItem", id, itineraryItem, 201)
	group := first.header.Get("X-Change-Set")
	for range 30 {
		next := s.native(t, token, "createItem", id, itineraryItem, 201, "X-Change-Set", group)
		if next.header.Get("X-Change-Set") != group {
			t.Fatal("edits split into different groups")
		}
	}
	// A single personal request removes all 31 items from the live view.
	restore := s.native(t, token, "restoreSnapshot", id+"/"+textField(t, snap.body, "id"), "", 200)
	wantSnapshotRestore(t, restore, 31)
	for _, g := range []string{group, restore.header.Get("X-Change-Set")} {
		data := s.native(t, token, "getChangeSet", id+"/"+g, "", 200).body
		wantFields(t, data, object{"status": "applied", "op_count": 31, "actor": object{
			"member_id": book.body["me"], "via": "web", "ai_connection_id": nil, "client_name": nil,
		}})
		rowsOf(t, data, "ops", 31)
	}
	rowsOf(t, s.native(t, token, "listChanges", id+"?status=held", "", 200).body, "items", 0)
	rowsOf(t, s.native(t, token, "getDay", id+"/2026-12-01", "", 200).body, "items", 0)
}

func TestNativeOfflineExpenseRetryAcrossLogoutAndBrowser(t *testing.T) {
	s := nativeDevSite(t)
	token := s.nativeDev(t, "阿树", "设备一")
	book := textField(t, s.native(t, token, "createBook", "", exampleBook, 201).body, "id")
	const key = "sample-offline-expense"
	first := s.native(t, token, "createExpense", book, ledgerExpense, 201, "Idempotency-Key", key)
	s.native(t, token, "logout", "", "", 204)
	next := s.nativeDev(t, "阿树", "设备一")
	if next == token {
		t.Fatal("relogin returned the revoked credential")
	}
	wantReplay(t, first, s.native(t, next, "createExpense", book, ledgerExpense, 201, "Idempotency-Key", key))
	web := s.login(t, "阿树")
	wantReplay(t, first, s.call(t, web, "createExpense", book, ledgerExpense, 201, "Idempotency-Key", key))
	row := rowsOf(t, s.native(t, next, "listExpenses", book, "", 200).body, "items", 1)[0]
	wantFields(t, row, object{"id": first.body["id"]})
	wantMoney(t, row, "amount", "CNY", 200)
}

func (s *site) nativeFile(t *testing.T, token, op, path string, upload []byte, status int) []byte {
	t.Helper()
	req := s.request(t, browser{}, op, path, "", "Authorization", "Bearer "+token)
	if upload != nil {
		req.Header.Set("Content-Type", "application/octet-stream")
		req.Body = io.NopCloser(bytes.NewReader(upload))
		req.ContentLength = int64(len(upload))
	}
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, req)
	r := s.check(t, op, w, status)
	if status == 404 {
		wantProblem(t, r, "not_found", nil)
	}
	if r.header.Get("Set-Cookie") != "" || bytes.Contains(w.Body.Bytes(), []byte(token)) ||
		strings.Contains(s.logs.String(), token) {
		t.Fatal("file request disclosed a credential or issued a cookie")
	}
	return w.Body.Bytes()
}

func TestNativeAlbumFilesAndSelectionRequireTheIssuingSession(t *testing.T) {
	s := nativeDevSite(t)
	token := s.nativeDev(t, "阿树", "设备一")
	same := s.nativeDev(t, "阿树", "设备二")
	other := s.nativeDev(t, "小禾", "设备三")
	s.native(t, other, "createBook", "", b8Trip, 201)
	id := textField(t, s.native(t, token, "createBook", "", b8Trip, 201).body, "id")
	data := b4CameraJPEG(t)
	input := ledgerInput(t, b8Input(data, "雾川.jpg", nil))
	entry := s.native(t, token, "registerAlbumPhoto", id, input, 201)
	photo := textField(t, entry.body, "id")
	path := id + "/" + photo
	s.nativeFile(t, other, "uploadAlbumContent", path, data, 404)
	s.nativeFile(t, token, "uploadAlbumContent", path, data, 204)
	s.native(t, token, "completeAlbumPhoto", path, "", 200)
	ok, err := s.files.Album.Process(t.Context())
	if err != nil || !ok {
		t.Fatal("failed to build album previews")
	}
	for _, op := range []string{"getAlbumThumb", "getAlbumPreview", "downloadAlbumOriginal"} {
		s.nativeFile(t, other, op, path, nil, 404)
		got := s.nativeFile(t, token, op, path, nil, 200)
		if op == "downloadAlbumOriginal" && !bytes.Equal(got, data) {
			t.Fatal("original bytes changed")
		}
	}
	items := ledgerInput(t, object{"ids": []string{photo}})
	wantProblem(t, s.native(t, other, "createAlbumDownload", id, items, 404), "not_found", nil)
	download := s.native(t, token, "createAlbumDownload", id, items, 201)
	ticket := textField(t, download.body, "selection")
	query := id + "?selection=" + ticket
	s.nativeFile(t, same, "downloadAlbum", query, nil, 404)
	s.nativeFile(t, other, "downloadAlbum", query, nil, 404)
	s.call(t, s.login(t, "阿树"), "downloadAlbum", query, "", 404)
	content := s.nativeFile(t, token, "downloadAlbum", query, nil, 200)
	s.nativeFile(t, token, "downloadAlbum", query, nil, 404)
	z, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil || len(z.File) != 1 {
		t.Fatal("expected one selected original")
	}
	r, err := z.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	got, readErr := io.ReadAll(io.LimitReader(r, int64(len(data)+1)))
	if err = r.Close(); err != nil || readErr != nil || !bytes.Equal(got, data) || strings.Contains(s.logs.String(), ticket) {
		t.Fatal("selection leaked or downloaded bytes did not match the upload")
	}
}

func TestNativeAttachmentsExportAndPersonalActionsRespectMembership(t *testing.T) {
	s := nativeDevSite(t)
	token := s.nativeDev(t, "阿树", "设备一")
	other := s.nativeDev(t, "小禾", "设备二")
	s.native(t, other, "createBook", "", exampleBook, 201)
	id := textField(t, s.native(t, token, "createBook", "", exampleBook, 201).body, "id")
	link := s.native(t, token, "setInvite", id, `{"enabled":true}`, 200)
	wantProblem(t, s.native(t, other, "setInvite", id, `{"enabled":false}`, 404), "not_found", nil)
	expense := s.native(t, token, "createExpense", id, personalExpense, 201)
	csv := s.nativeFile(t, token, "exportExpensesCSV", id, nil, 200)
	if !bytes.Contains(csv, []byte(textField(t, expense.body, "id"))) {
		t.Fatal("personal expense missing from own CSV")
	}
	s.nativeFile(t, other, "exportExpensesCSV", id, nil, 404)
	for _, format := range []string{"markdown", "archive"} {
		exportResponse(t, s, browser{}, id, format, http.MethodGet, 200, "Authorization", "Bearer "+token)
		exportResponse(t, s, browser{}, id, format, http.MethodGet, 404, "Authorization", "Bearer "+other)
	}
	form := b4PNG(t)
	file := form.send(t, s, browser{}, "uploadAttachment", id, 201, "Authorization", "Bearer "+token)
	path := id + "/" + textField(t, file.body, "id")
	for _, op := range []string{"getAttachmentContent", "getAttachmentThumbnail"} {
		s.nativeFile(t, token, op, path, nil, 200)
		s.nativeFile(t, other, op, path, nil, 404)
	}
	// Joining the book does not grant access to the other person's inbox or spend.
	s.native(t, other, "acceptInvite", inviteToken(t, link), "", 201)
	s.nativeFile(t, other, "getAttachmentContent", path, nil, 404)
	s.nativeFile(t, other, "getAttachmentThumbnail", path, nil, 404)
	otherCSV := s.nativeFile(t, other, "exportExpensesCSV", id, nil, 200)
	if bytes.Contains(otherCSV, []byte(textField(t, expense.body, "id"))) {
		t.Fatal("personal spend leaked to a companion")
	}
	invite := inviteToken(t, link)
	wantFields(t, s.native(t, other, "getInviteCover", invite, "", 200).body, object{"my_book_id": id})
	s.native(t, other, "logout", "", "", 204)
	wantProblem(t, s.native(t, other, "getInviteCover", invite, "", 401), "unauthenticated", nil)
	wantFields(t, s.call(t, browser{}, "getInviteCover", invite, "", 200).body, object{"my_book_id": nil})
}
