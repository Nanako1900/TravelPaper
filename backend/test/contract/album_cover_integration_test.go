//go:build integration

package contract_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestB8CoverFromPreviewUsesOneReversibleChangeSet(t *testing.T) {
	s := b8Book(t)
	peer, _ := itineraryPeer(t, s.site, s.who, s.book)
	path := s.upload(t, b4CameraJPEG(t), "雾川.jpg", nil)
	const target = `{"target":{"type":"day","id":"2099-01-01"}}`
	set := func(status int) reply {
		t.Helper()
		return s.call(t, peer, "useAlbumPhoto", path, target, status, "If-Match", `"0"`, "Idempotency-Key", "album-day")
	}
	wantProblem(t, set(409), "preview_not_ready", nil)
	s.process(t)
	cover := set(201)
	wantReplay(t, cover, set(201))
	wantFields(t, cover.body, object{"version": 1, "origin": "own", "source_name": "阿树"})
	id := textField(t, cover.body, "id")
	if id == b8ID(path) || len(cover.body) != 4 {
		t.Fatal("unexpected public album cover result")
	}
	day := func() object {
		return obj(t, s.call(t, s.who, "getDay", s.book+"/2099-01-01", "", 200).body["day"])
	}
	wantFields(t, day(), object{"photo_id": id, "version": 1})
	var compact bool
	err := s.pool.QueryRow(t.Context(), `SELECT data->'photo'='{"origin":"own","source_name":"阿树"}'::jsonb
 FROM tp_attachments WHERE book_id=$1 AND entity_key=$2`, s.book, id).Scan(&compact)
	if err != nil || !compact {
		t.Fatal("album cover stored extra credit fields")
	}
	attachment := s.call(t, s.who, "getAttachment", s.book+"/"+id, "", 200).body
	credit := object{"origin": "own", "source_name": "阿树", "source_url": nil}
	if !reflect.DeepEqual(attachment["photo"], credit) {
		t.Fatal("album cover must expose only the standard three photo fields")
	}
	group := s.book + "/" + cover.header.Get("X-Change-Set")
	diff := s.call(t, peer, "getChangeSet", group, "", 200).body
	wantFields(t, diff, object{"op_count": 2})
	serialized, err := json.Marshal(diff)
	if err != nil || bytes.Contains(serialized, []byte(b8ID(path))) || bytes.Contains(serialized, []byte("/album/")) {
		t.Fatal("change set linked back to original")
	}
	s.call(t, s.who, "deleteAlbumPhoto", path, "", 200, "If-Match", `"2"`)
	s.call(t, s.who, "getAttachment", s.book+"/"+id, "", 200)
	// A selected derivative can be published independently. The original
	// and its private identifiers must never follow the cover into a share.
	public := anonymousShare(t, s.site)
	token := newShareToken(t, saveShare(t, s.site, s.who, s.book, 0, openShare))
	view, raw := public.read(t, token, "", 200)
	photo := obj(t, rowsOf(t, view, "days", 5)[0]["photo"])
	wantFields(t, photo, credit)
	for _, field := range []string{"author", "license"} {
		if _, found := photo[field]; found {
			t.Fatalf("obsolete public photo field %s", field)
		}
	}
	if bytes.Contains(raw, []byte(b8ID(path))) || bytes.Contains(raw, []byte("/album/")) || bytes.Contains(raw, []byte("_source_only")) {
		t.Fatal("album metadata in derivative projection")
	}
	_, jpeg := public.read(t, token, id, 200)
	if bytes.Contains(jpeg, []byte("Exif")) || bytes.Equal(jpeg, b4CameraJPEG(t)) {
		t.Fatal("public cover retained original")
	}
	public.read(t, token, b8ID(path), 404)
	s.call(t, peer, "revertChangeSet", group, "", 200)
	public.read(t, token, id, 404)
	wantFields(t, day(), object{"photo_id": nil})
	s.call(t, s.who, "getAttachment", s.book+"/"+id, "", 404)
	wantFields(t, s.call(t, s.who, "getAlbumPhoto", path, "", 200).body, object{"state": "deleted"})
}

func TestB8MCPRedactionCoverConflictsAndHeldChanges(t *testing.T) {
	v := visit(t)
	s := &b8Site{v.site, v.owner, v.book, v.member}
	path := s.upload(t, b4CameraJPEG(t), "星原.jpg", nil)
	item := v.call(t, v.owner, "createItem", v.book, itineraryItem, 201)
	id := textField(t, item.body, "id")
	use := object{"book_id": v.book, "photo_id": b8ID(path), "version": 1, "target": b4Target("item", id)}
	v.tool(t, "use_album_photo", use, "preview_not_ready")
	s.process(t)
	page := v.tool(t, "get_album", object{"book_id": v.book, "unsorted": true, "limit": 1}, "")
	entry := rowsOf(t, page, "items", 1)[0]
	expected := object{"id": b8ID(path), "date": nil, "item_id": nil, "uploaded_by_member_id": v.member, "taken_at": nil, "preview": "ready"}
	if !reflect.DeepEqual(entry, expected) {
		t.Fatal("album projection was not metadata-only")
	}
	wantFields(t, obj(t, page["summary"]), object{"total": 1, "unsorted": 1})
	v.tool(t, "get_album", object{"book_id": v.book, "include_files": true}, "invalid_request")
	v.tool(t, "apply_changes", object{"book_id": v.book, "ops": []object{{"tool": "use_album_photo", "arguments": use}}}, "invalid_request")
	res := v.tool(t, "use_album_photo", use, "")
	if len(res) != 3 || !core.ValidID(textField(t, res, "change_set_id")) || res["version"] != float64(1) {
		t.Fatal("cover result leaked metadata")
	}
	selected := textField(t, res, "id")
	read := func() object { return s.call(t, v.peer, "getItem", v.book+"/"+id, "", 200).body }
	wantFields(t, read(), object{"cover_photo_id": selected, "version": 2})
	conflict := v.tool(t, "use_album_photo", use, "version_conflict")
	for _, value := range []object{page, res, conflict} {
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal("marshal tool result")
		}
		for _, private := range []string{"http:", "https:", "data:image", "/album/", "星原.jpg", "sha256", "source_url", "url\""} {
			if strings.Contains(string(raw), private) {
				t.Fatal("MCP exposed a private value")
			}
		}
	}
	v.edit(t, textField(t, v.grant(t), "id"), `{"hold_changes":true}`, 1)
	second := v.call(t, v.owner, "createItem", v.book, itineraryItem, 201)
	id = textField(t, second.body, "id")
	use["target"] = b4Target("item", id)
	held := v.held(t, "use_album_photo", use)
	wantFields(t, read(), object{"cover_photo_id": nil})
	v.call(t, v.owner, "confirmChangeSet", v.book+"/"+held, "", 200)
	if !core.ValidID(textField(t, read(), "cover_photo_id")) {
		t.Fatal("held cover did not apply")
	}
}
