//go:build integration

package contract_test

import (
	"bytes"
	"fmt"
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestB8FiltersOrderAtomicMoveAndActivity(t *testing.T) {
	s := b8Book(t)
	peer, _ := itineraryPeer(t, s.site, s.who, s.book)
	item := s.call(t, s.who, "createItem", s.book, `{"date":"2099-01-02","title":"雾川"}`, 201)
	id := textField(t, item.body, "id")
	input := object{"item_id": id}
	noTime := s.upload(t, []byte{1}, "星原.png", input)
	input["taken_at"] = "2099-01-02T02:00:00Z"
	later := s.upload(t, []byte{2}, "星原.jpg", input)
	input["taken_at"] = "2099-01-01T20:00:00Z"
	early := s.upload(t, []byte{3}, "雾川.gif", input)
	orphan := s.upload(t, []byte{4}, "雾川.png", object{"taken_at": "2099-01-15T01:00:00Z"})
	overview := s.call(t, s.who, "getAlbum", s.book, "", 200).body
	wantFields(t, overview, object{"unsorted": 1, "total": 4, "used_bytes": 4})
	wantFields(t, rowsOf(t, overview, "by_item", 1)[0], object{"item_id": id, "count": 3})
	wantFields(t, rowsOf(t, overview, "by_member", 1)[0], object{"member_id": s.member, "count": 4})
	wantFields(t, rowsOf(t, overview, "by_date", 1)[0], object{"date": "2099-01-02", "count": 3})
	list := func(filter string) object { return s.call(t, peer, "listAlbumPhotos", s.book+"?"+filter, "", 200).body }
	wantFields(t, rowsOf(t, list("unsorted=true"), "items", 1)[0], object{"id": b8ID(orphan), "date": nil})
	filter := "member_id=" + s.member + "&item_id=" + id + "&date=2099-01-02&limit=2"
	page := list(filter)
	first := rowsOf(t, page, "items", 2)
	wantFields(t, first[0], object{"id": b8ID(early)})
	wantFields(t, first[1], object{"id": b8ID(later)})
	last := list(filter + "&cursor=" + textField(t, page, "next_cursor"))
	wantFields(t, last, object{"next_cursor": nil})
	wantFields(t, rowsOf(t, last, "items", 1)[0], object{"id": b8ID(noTime), "taken_at": nil})
	events := s.call(t, peer, "listAlbumActivity", s.book+"?limit=1", "", 200).body
	wantFields(t, rowsOf(t, events, "items", 1)[0], object{"count": 1, "date": nil})
	events = s.call(t, peer, "listAlbumActivity", s.book+"?limit=1&cursor="+textField(t, events, "next_cursor"), "", 200).body
	wantFields(t, rowsOf(t, events, "items", 1)[0], object{"count": 3, "item_id": id, "member_id": s.member})
	_, err := s.pool.Exec(t.Context(), "UPDATE album_activity SET last_uploaded_at=now()-interval '11 minutes'")
	testdb.Require(t, err)
	s.upload(t, []byte{5}, "星原.jpg", input)
	rowsOf(t, s.call(t, peer, "listAlbumActivity", s.book, "", 200).body, "items", 3)
	move := func(version, status int) reply {
		body := fmt.Sprintf(`{"photos":[{"id":%q,"version":2},{"id":%q,"version":%d}],"destination":{"date":"2099-01-03"}}`, b8ID(later), b8ID(early), version)
		return s.call(t, peer, "moveAlbumPhotos", s.book, body, status)
	}
	wantProblem(t, move(1, 409), "version_conflict", object{"current": first[0]})
	wantFields(t, s.call(t, peer, "getAlbumPhoto", later, "", 200).body, first[1])
	moved := rowsOf(t, move(2, 200).body, "items", 2)
	for i, expected := range []string{later, early} {
		wantFields(t, moved[i], object{"id": b8ID(expected), "version": 3, "date": "2099-01-03", "item_id": nil})
	}
	r := s.call(t, peer, "patchAlbumPhoto", orphan, `{"item_id":"`+id+`"}`, 200, "If-Match", `"2"`)
	wantFields(t, r.body, object{"date": "2099-01-02", "item_id": id})
	r = s.call(t, peer, "patchAlbumPhoto", orphan, `{"item_id":null}`, 200, "If-Match", `"3"`)
	wantFields(t, r.body, object{"date": "2099-01-02", "item_id": nil})
}

func TestB8PhotoKeepsDayAcrossItemMovesRemovalRestoreAndTimezone(t *testing.T) {
	s := b8Book(t)
	item := s.call(t, s.who, "createItem", s.book, `{"date":"2099-01-02","title":"星原"}`, 201)
	id := textField(t, item.body, "id")
	path := s.upload(t, []byte{1}, "雾川.jpg", object{"item_id": id})
	auto := s.upload(t, []byte{2}, "星原.jpg", object{"taken_at": "2099-01-01T19:00:00Z"})
	s.call(t, s.who, "patchBook", s.book, `{"timezone":"UTC"}`, 200, "If-Match", `"1"`)
	wantFields(t, s.call(t, s.who, "getAlbumPhoto", auto, "", 200).body, object{"date": "2099-01-02"})
	s.call(t, s.who, "moveItem", s.book+"/"+id, `{"date":"2099-01-04"}`, 200, "If-Match", `"1"`)
	read := func() object { return s.call(t, s.who, "getAlbumPhoto", path, "", 200).body }
	wantFields(t, read(), object{"date": "2099-01-02", "item_id": id, "version": 2})
	s.call(t, s.who, "deleteItem", s.book+"/"+id, "", 204, "If-Match", `"2"`)
	wantFields(t, read(), object{"date": "2099-01-02", "item_id": nil, "version": 3})
	trash := rowsOf(t, s.call(t, s.who, "listTrash", s.book, "", 200).body, "items", 1)
	s.call(t, s.who, "restoreTrashEntry", s.book+"/"+textField(t, trash[0], "id"), "", 200)
	wantFields(t, read(), object{"date": "2099-01-02", "item_id": nil, "version": 3})
}

func TestB8HistorySnapshotsRestoreAndPortableExportExcludeAlbum(t *testing.T) {
	s := b8Book(t)
	snap := saveSnapshot(t, s.site, s.who, s.book)
	history := func() object { return s.call(t, s.who, "listChanges", s.book, "", 200).body }
	before := history()
	data := b4CameraJPEG(t)
	path := s.upload(t, data, "雾川.jpg", nil)
	s.process(t)
	s.call(t, s.who, "patchAlbumPhoto", path, `{"date":"2099-01-02"}`, 200, "If-Match", `"2"`)
	s.call(t, s.who, "deleteAlbumPhoto", path, "", 200, "If-Match", `"3"`)
	rowsOf(t, s.call(t, s.who, "listTrash", s.book, "", 200).body, "items", 0)
	s.call(t, s.who, "restoreAlbumPhoto", path, "", 200, "If-Match", `"4"`)
	if !reflect.DeepEqual(history(), before) {
		t.Fatal("album appeared in change sets")
	}
	wantSnapshotEqual(t, s.site, s.who, s.book, snap, "")
	now := saveSnapshot(t, s.site, s.who, s.book)
	wantSnapshotEqual(t, s.site, s.who, s.book, snap, now)
	s.call(t, s.who, "patchDay", s.book+"/2099-01-02", `{"city":"星原"}`, 200, "If-Match", `"0"`)
	s.call(t, s.who, "restoreSnapshot", s.book+"/"+snap, "{}", 200)
	wantFields(t, s.call(t, s.who, "getAlbumPhoto", path, "", 200).body, object{"date": "2099-01-02", "version": 5})
	archive := exportResponse(t, s.site, s.who, s.book, "archive", "GET", 200)
	files := exportUnzip(t, archive, []string{b8ID(path), "雾川.jpg", "album/"})
	if len(files) != 2 || !bytes.Equal(s.get(t, "downloadAlbumOriginal", path, 200).Body.Bytes(), data) {
		t.Fatal("unexpected export or restore changed album")
	}
}
