//go:build integration

package contract_test

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestB8BatchOwnershipVersionsAndVisibility(t *testing.T) {
	s := b8Book(t)
	peer, _ := itineraryPeer(t, s.site, s.who, s.book)
	a := s.upload(t, []byte{1}, "雾川.jpg", nil)
	b := s.upload(t, []byte{2}, "星原.jpg", nil)
	pending := s.register(t, []byte{3}, "雾川.raw", nil)
	batch := func(who browser, op, other string, version, last, status int) reply {
		body := fmt.Sprintf(`{"photos":[{"id":%q,"version":%d},{"id":%q,"version":%d}]}`, b8ID(a), version, b8ID(other), last)
		return s.call(t, who, op, s.book, body, status)
	}
	read := func(want string) {
		t.Helper()
		wantFields(t, s.call(t, s.who, "getAlbumPhoto", a, "", 200).body, object{"state": want})
	}
	batch(peer, "deleteAlbumPhotos", b, 2, 2, 404)
	batch(s.who, "deleteAlbumPhotos", a, 2, 2, 400)
	batch(s.who, "deleteAlbumPhotos", pending, 2, 1, 404)
	batch(s.who, "deleteAlbumPhotos", b, 2, 1, 409)
	read("ready")
	rows := rowsOf(t, batch(s.who, "deleteAlbumPhotos", b, 2, 2, 200).body, "items", 2)
	for i, id := range []string{a, b} {
		wantFields(t, rows[i], object{"id": b8ID(id), "state": "deleted", "version": 3})
	}
	batch(peer, "restoreAlbumPhotos", b, 3, 3, 404)
	batch(s.who, "restoreAlbumPhotos", b, 3, 2, 409)
	read("deleted")
	rowsOf(t, s.call(t, s.who, "listAlbumPhotos", s.book+"?state=deleted", "", 200).body, "items", 2)
	rowsOf(t, s.call(t, peer, "listAlbumPhotos", s.book+"?state=deleted", "", 200).body, "items", 0)
	rows = rowsOf(t, batch(s.who, "restoreAlbumPhotos", b, 3, 3, 200).body, "items", 2)
	for i, id := range []string{a, b} {
		wantFields(t, rows[i], object{"id": b8ID(id), "state": "ready", "version": 4})
	}
	wantFields(t, s.call(t, s.who, "getAlbum", s.book, "", 200).body, object{"total": 2, "used_bytes": 3})
}

func TestB8RecoveryListAndCameraNamePolicy(t *testing.T) {
	s := b8Book(t)
	peer, _ := itineraryPeer(t, s.site, s.who, s.book)
	data := b4PNG(t).file
	for _, dirty := range []object{{"width": 1}, {"height": 1}, {"width": nil, "height": 1}, {"width": 2, "height": 0}, {"width": 1, "height": 2147483648}, {"filename": "雾川\u202E.png"}, {"filename": "星原\u2069.jpg"}} {
		s.call(t, s.who, "registerAlbumPhoto", s.book, ledgerInput(t, b8Input(data, "雾川.png", dirty)), 400)
	}
	p := s.register(t, data, "雾川.png", object{"width": 14, "height": 16})
	own := s.call(t, s.who, "listAlbumPhotos", s.book+"?state=uploading", "", 200).body
	wantFields(t, rowsOf(t, own, "items", 1)[0], object{"id": b8ID(p), "state": "uploading", "width": 14, "height": 16})
	rowsOf(t, s.call(t, peer, "listAlbumPhotos", s.book+"?state=uploading", "", 200).body, "items", 0)
	s.put(t, p, data, false, 204)
	s.call(t, s.who, "completeAlbumPhoto", p, "", 200)
	s.process(t)
	photo := s.call(t, s.who, "getAlbumPhoto", p, "", 200).body
	if photo["width"] == nil || photo["height"] == nil || photo["width"] == float64(14) && photo["height"] == float64(16) {
		t.Fatal("client hint not replaced")
	}
	rowsOf(t, s.call(t, s.who, "listAlbumPhotos", s.book+"?state=uploading", "", 200).body, "items", 0)
	for _, name := range []string{"雾川.jpg.exe", "星原.html", "星原", "星原.png."} {
		unknown := []byte("<html>" + name)
		path := s.register(t, unknown, name, object{"declared_mime": "image/jpeg"})
		wantProblem(t, s.put(t, path, unknown, false, 422), "unsupported_album_file", nil)
		s.absent(t, path, "original")
	}
	payload := []byte("示例之旅")
	raw := s.upload(t, payload, "雾川.NEF", nil)
	if !bytes.Equal(payload, s.get(t, "downloadAlbumOriginal", raw, 200).Body.Bytes()) {
		t.Fatal("RAW changed")
	}
	for _, q := range []string{"state=unknown", "state=ready&deleted=true", "without_item=true", "item_id=" + b8ID(p) + "&date=2099-01-02&without_item=true", "cursor=" + b8ID(p)} {
		s.call(t, peer, "listAlbumPhotos", s.book+"?"+q, "", 400)
	}
}

func TestB8PersonalReservationsAreBoundedAndReleased(t *testing.T) {
	s := b8Book(t)
	peer, _ := itineraryPeer(t, s.site, s.who, s.book)
	register := func(actor browser, i byte, size, status int) reply {
		return s.call(t, actor, "registerAlbumPhoto", s.book, ledgerInput(t, b8Input([]byte{i}, "雾川.jpg", object{"size": size})), status)
	}
	for i := range byte(20) {
		register(s.who, i, 100000000, 201)
	}
	wantProblem(t, register(s.who, 20, 1, 409), "upload_reservation_limit", nil)
	register(peer, 20, 1, 201)
	prior := register(s.who, 0, 100000000, 200)
	s.call(t, s.who, "deleteAlbumPhoto", s.book+"/"+textField(t, prior.body, "id"), "", 204, "If-Match", `"1"`)
	for i := byte(20); i < 51; i++ {
		register(s.who, i, 1, 201)
	}
	wantProblem(t, register(s.who, 51, 1, 409), "upload_reservation_limit", nil)
	one := register(s.who, 20, 1, 200)
	p := s.book + "/" + textField(t, one.body, "id")
	s.put(t, p, []byte{20}, false, 204)
	s.call(t, s.who, "completeAlbumPhoto", p, "", 200)
	register(s.who, 51, 1, 201)
}

func TestB8CursorsKeepSortKeysDuringConcurrentEdits(t *testing.T) {
	s := b8Book(t)
	day := "2099-01-02"
	other := "2099-01-03"
	a := s.upload(t, []byte{1}, "雾川.jpg", object{"date": day})
	b := s.upload(t, []byte{2}, "星原.jpg", object{"date": day})
	c := s.upload(t, []byte{3}, "雾川.jpg", object{"date": day})
	item := s.call(t, s.who, "createItem", s.book, `{"date":"2099-01-02","title":"星原"}`, 201)
	id := textField(t, item.body, "id")
	s.upload(t, []byte{4}, "雾川.jpg", object{"item_id": id})
	q := "?date=" + day + "&without_item=true"
	s.download(t, s.book+q, 3)
	page := func(cursor string) (string, string) {
		t.Helper()
		filter := q + "&limit=1"
		if cursor != "" {
			filter += "&cursor=" + cursor
		}
		r := s.call(t, s.who, "listAlbumPhotos", s.book+filter, "", 200).body
		next, _ := r["next_cursor"].(string)
		return textField(t, rowsOf(t, r, "items", 1)[0], "id"), next
	}
	first, next := page("")
	if first != b8ID(a) || next == first || next == "" {
		t.Fatal("missing sort key")
	}
	s.call(t, s.who, "deleteAlbumPhoto", a, "", 200, "If-Match", `"2"`)
	second, next := page(next)
	if second != b8ID(b) {
		t.Fatal("deleted row shifted page")
	}
	s.call(t, s.who, "patchAlbumPhoto", b, ledgerInput(t, object{"date": other}), 200, "If-Match", `"2"`)
	last, end := page(next)
	if last != b8ID(c) || end != "" {
		t.Fatal("moved row shifted page")
	}
	_, err := s.pool.Exec(t.Context(), "UPDATE album_activity SET last_uploaded_at=now()-interval '5 minutes' WHERE item_id IS NULL")
	testdb.Require(t, err)
	events := func(extra string) object {
		return s.call(t, s.who, "listAlbumActivity", s.book+"?limit=1"+extra, "", 200).body
	}
	before := textField(t, events(""), "next_cursor")
	s.upload(t, []byte{5}, "星原.jpg", object{"date": other})
	s.upload(t, []byte{6}, "雾川.jpg", object{"item_id": id})
	wantFields(t, rowsOf(t, events("&cursor="+before), "items", 1)[0], object{"date": day, "item_id": nil, "count": 3})
}
