//go:build integration

package contract_test

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestB8EveryRouteHidesOtherBooksAndRejectsBearer(t *testing.T) {
	v := visit(t)
	s := &b8Site{v.site, v.owner, v.book, v.member}
	path := s.upload(t, b4CameraJPEG(t), "雾川.jpg", nil)
	s.process(t)
	visitor := s.login(t, "团团")
	s.call(t, visitor, "createBook", "", b8Trip, 201)
	// The outsider's account name is present as an unclaimed name here.
	s.call(t, v.owner, "createMember", v.book, `{"name":"团团"}`, 201)
	in := ledgerInput(t, b8Input([]byte{1}, "雾川.png", nil))
	s.call(t, visitor, "registerAlbumPhoto", v.book, in, 404)
	count := 0
	for pattern, raw := range obj(t, s.d.root["paths"]) {
		if !strings.HasPrefix(pattern, routeBook+"/album") {
			continue
		}
		for verb, value := range obj(t, raw) {
			if verb == "parameters" {
				continue
			}
			count++
			op := textField(t, obj(t, value), "operationId")
			ids := v.book
			if strings.Contains(pattern, "{id}") {
				ids = path
			}
			t.Run(op, func(t *testing.T) {
				// Even malformed arguments must not reveal another book's data.
				wantProblem(t, s.call(t, visitor, op, ids, "", 404), "not_found", nil)
				wantProblem(t, s.call(t, browser{}, op, ids, "", 401), "unauthenticated", nil)
				wantProblem(t, s.call(t, browser{}, op, ids, "", 403, "Authorization", "Bearer "+v.access), "human_only", nil)
				if verb != "get" {
					wantProblem(t, s.call(t, browser{token: v.owner.token}, op, ids, "", 403), "forbidden", nil)
				}
			})
		}
	}
	if count != 20 {
		t.Fatalf("checked %d operations", count)
	}
}

func TestB8PreviewCacheSeparatesSessionsAndRechecksConditionalAccess(t *testing.T) {
	s := b8Book(t)
	path := s.upload(t, b4CameraJPEG(t), "雾川.jpg", nil)
	s.process(t)
	peer, member := itineraryPeer(t, s.site, s.who, s.book)
	b := &b8Site{s.site, peer, s.book, member}
	tags := make(map[string]string)
	for _, op := range []string{"getAlbumPreview", "getAlbumThumb"} {
		h := b.get(t, op, path, 200).Header()
		tag := h.Get("ETag")
		check := b.get(t, op, path, 304, "If-None-Match", tag).Header()
		if tag == "" || check.Get("ETag") != tag || h.Get("Vary") != "Cookie, Authorization" || check.Get("Vary") != h.Get("Vary") {
			t.Fatal("cached JPEG and validation must use the same session boundary")
		}
		tags[op] = tag
	}
	s.call(t, peer, "leaveBook", s.book, "", 200, "If-Match", `"1"`)
	for op, tag := range tags {
		w := b.get(t, op, path, 404, "If-None-Match", tag)
		if w.Header().Get("ETag") != "" || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("a stale validator must not reveal the preview to a former member")
		}
	}
}

func TestB8OwnerOnlyTransfersAndLifecycle(t *testing.T) {
	s := b8Book(t)
	peer, member := itineraryPeer(t, s.site, s.who, s.book)
	b := &b8Site{s.site, peer, s.book, member}
	data := b4CameraJPEG(t)
	path := s.register(t, data, "雾川.jpg", nil)
	b.call(t, peer, "getAlbumPhoto", path, "", 404)
	b.put(t, path, data, false, 404)
	b.put(t, path, data, true, 404)
	b.call(t, peer, "completeAlbumPhoto", path, "", 404)
	b.call(t, peer, "deleteAlbumPhoto", path, "", 404, "If-Match", `"1"`)
	s.put(t, path, data, false, 204)
	s.call(t, s.who, "completeAlbumPhoto", path, "", 200)
	b.call(t, peer, "deleteAlbumPhoto", path, "", 404, "If-Match", `"2"`)
	if !bytes.Equal(b.get(t, "downloadAlbumOriginal", path, 200).Body.Bytes(), data) {
		t.Fatal("member cannot read original")
	}
	other := b.upload(t, data, "雾川.jpg", nil)
	if path == other {
		t.Fatal("different uploader deduplicated")
	}
	wantFields(t, s.call(t, s.who, "getAlbum", s.book, "", 200).body, object{"total": 2, "used_bytes": 2 * len(data)})
	s.call(t, s.who, "deleteAlbumPhoto", path, "", 200, "If-Match", `"2"`)
	b.call(t, peer, "getAlbumPhoto", path, "", 404)
	b.call(t, peer, "restoreAlbumPhoto", path, "", 404, "If-Match", `"3"`)
	rowsOf(t, b.call(t, peer, "listAlbumPhotos", s.book+"?deleted=true", "", 200).body, "items", 0)
	rowsOf(t, s.call(t, s.who, "listAlbumPhotos", s.book+"?deleted=true", "", 200).body, "items", 1)
	s.call(t, peer, "leaveBook", s.book, "", 200, "If-Match", `"1"`)
	b.call(t, peer, "downloadAlbumOriginal", other, "", 404)
	wantFields(t, s.call(t, s.who, "getAlbumPhoto", other, "", 200).body, object{"uploaded_by_member_id": member})
	former := rowsOf(t, s.call(t, s.who, "listMembers", s.book, "", 200).body, "items", 2)[1]
	wantFields(t, former, object{"id": member, "status": "left", "name": "小禾"})
	s.call(t, s.who, "deleteAlbumPhoto", other, "", 404, "If-Match", `"2"`)
}

func TestB8ShareNeverPublishesAlbumEvenWithGuessedIDs(t *testing.T) {
	s := b8Book(t)
	path := s.upload(t, b4CameraJPEG(t), "雾川.jpg", nil)
	s.process(t)
	token := newShareToken(t, saveShare(t, s.site, s.who, s.book, 0, openShare))
	public := anonymousShare(t, s.site)
	_, body := public.read(t, token, "", 200)
	for _, private := range []string{"album", b8ID(path), "雾川.jpg", "sha256"} {
		if bytes.Contains(body, []byte(private)) {
			t.Fatal("private photo metadata in public projection")
		}
	}
	public.read(t, token, b8ID(path), 404)
	for _, part := range []string{"", "/thumb", "/preview", "/original"} {
		req := httptest.NewRequestWithContext(t.Context(), "GET", "/api/v1/public/books/"+token+"/album/photos/"+b8ID(path)+part, nil)
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, req)
		if w.Code != 404 {
			t.Fatal("public album route exists")
		}
	}
	s.call(t, browser{}, "downloadAlbumOriginal", path+"?token="+token, "", 401)
	s.call(t, s.who, "getAttachment", path, "", 404)
	other := s.call(t, s.who, "createBook", "", b8Trip, 201).body
	s.call(t, s.who, "getAlbumPhoto", textField(t, other, "id")+"/"+b8ID(path), "", 404)
	if !core.ValidID(b8ID(path)) || strings.Contains(s.logs.String(), token) {
		t.Fatal("invalid fixture or share credential in logs")
	}
}
