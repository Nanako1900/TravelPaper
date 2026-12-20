//go:build integration

package contract_test

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

type sharePhoto struct {
	id     string
	source object
	file   []byte
}

// A distinct width prevents a hidden stay and an unrelated public photo
// from accidentally exercising the same deduplicated object.
func uploadSharePhoto(t *testing.T, s *site, a browser, book, kind, target, origin string, index int) sharePhoto {
	t.Helper()
	f := b4Photo(t, kind, target)
	img := image.NewGray(image.Rect(0, 0, 8+index, 4))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	f.file = buf.Bytes()
	f.photo["origin"] = origin
	f.photo["source_url"] = fmt.Sprintf("https://example.org/%d.png", index)
	f.photo["license"] = fmt.Sprintf("sample-license-%d", index)
	saved := f.send(t, s, a, "addPhoto", book, 201)
	wantFields(t, saved.body, object{"role": "photo", "target": f.target, "photo": f.photo, "visibility": "book"})
	id := textField(t, saved.body, "id")
	file := b4Download(t, s, a, book+"/"+id, "getAttachmentContent", "image/jpeg", `inline; filename="image.jpg"`)
	return sharePhoto{id: id, source: f.photo, file: file}
}

func (p sharePhoto) public(token string) object {
	return object{"url": publicSchemaPhotos + token + "/photos/" + p.id, "source_name": p.source["source_name"],
		"source_url": p.source["source_url"], "origin": p.source["origin"], "author": p.source["author"], "license": p.source["license"]}
}

func (r shareReader) allowed(t *testing.T, token string, p sharePhoto) {
	t.Helper()
	_, data := r.read(t, token, p.id, 200)
	if !bytes.Equal(data, p.file) {
		t.Fatal("public image differs from the corresponding stored photo")
	}
}

func (r shareReader) cover(t *testing.T, token string, p sharePhoto) {
	t.Helper()
	book, _ := r.read(t, token, "", 200)
	wantFields(t, book, object{"title": "示例之旅", "cover_photo": p.public(token)})
	r.allowed(t, token, p)
}

func TestB5ShareRotationReopeningExpiryAndSoftDeletion(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, book)
	invite := inviteToken(t, s.call(t, a, "getInvite", book, "", 200))
	p := uploadSharePhoto(t, s, a, book, "book", book, "own", 1)
	reader := anonymousShare(t, s)
	first := newShareToken(t, saveShare(t, s, a, book, 0, openShare))
	reader.cover(t, first, p)
	reader.read(t, first, core.NewID(), 404)
	for _, invalid := range []string{strings.Repeat("A", 43), first[:42], first + "A", invite} {
		reader.rejected(t, invalid, p.id)
	}
	wantProblem(t, s.call(t, browser{}, "getInviteCover", first, "", 404), "not_found", nil)
	second := newShareToken(t, saveShare(t, s, b, book, 1, `{"rotate":true}`), first)
	reader.rejected(t, first, p.id)
	reader.cover(t, second, p)
	closed := saveShare(t, s, a, book, 2, closeShare)
	wantFields(t, closed.body, object{"enabled": false, "url": nil, "token": nil})
	reader.rejected(t, second, p.id)
	third := newShareToken(t, saveShare(t, s, b, book, 3, openShare), first, second)
	reader.rejected(t, second, p.id)
	reader.cover(t, third, p)
	future := saveShare(t, s, b, book, 4, `{"expires_on":"2999-12-31"}`)
	wantFields(t, future.body, object{"expires_on": "2999-12-31", "expires_at": "2999-12-31T15:00:00Z", "token": third})
	reader.cover(t, third, p)
	expired := saveShare(t, s, b, book, 5, `{"expires_at":"2000-01-01T15:00:00Z"}`)
	wantFields(t, expired.body, object{"expires_on": "2000-01-01", "expires_at": "2000-01-01T15:00:00Z", "token": third})
	reader.rejected(t, third, p.id)
	renewed := saveShare(t, s, a, book, 6, `{"expires_on":null}`)
	wantFields(t, renewed.body, object{"expires_on": nil, "expires_at": nil})
	fourth := newShareToken(t, renewed, first, second, third)
	reader.rejected(t, third, p.id)
	reader.cover(t, fourth, p)
	s.call(t, a, "requestBookDeletion", book, "", 200, "If-Match", `"1"`)
	reader.cover(t, fourth, p)
	s.call(t, b, "approveBookDeletion", book, "", 200, "If-Match", `"2"`)
	reader.rejected(t, fourth, p.id)
	wantProblem(t, s.call(t, b, "getShare", book, "", 404), "not_found", nil)
	shareLogs(t, s, first, second, third, fourth, invite, book, p.id, a.token, b.token, a.csrf, b.csrf)
}

func TestB5SharePhotoRequiresCurrentSelectionAndMatchingBook(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	other := textField(t, s.call(t, a, "createBook", "", exampleBook, 201).body, "id")
	otherPhoto := uploadSharePhoto(t, s, a, other, "book", other, "own", 1)
	first := uploadSharePhoto(t, s, a, book, "book", book, "own", 2)
	next := uploadSharePhoto(t, s, a, book, "book", book, "own", 3)
	reader := anonymousShare(t, s)
	reader.user = a
	token := newShareToken(t, saveShare(t, s, a, book, 0, openShare))
	otherToken := newShareToken(t, saveShare(t, s, a, other, 0, openShare), token)
	reader.cover(t, otherToken, otherPhoto)
	reader.cover(t, token, first)
	for _, id := range []string{next.id, otherPhoto.id, core.NewID(), "invalid"} {
		reader.read(t, token, id, 404)
	}
	reader.read(t, otherToken, first.id, 404)
	s.call(t, a, "patchBook", book, ledgerInput(t, object{"cover_photo_id": next.id}), 200, "If-Match", `"1"`)
	reader.cover(t, token, next)
	reader.read(t, token, first.id, 404)
	s.call(t, a, "deleteAttachment", book+"/"+next.id, "", 204, "If-Match", `"1"`)
	reader.read(t, token, next.id, 404)
	reader.cover(t, token, first)
	shareLogs(t, s, token, otherToken, book, other, otherPhoto.id, first.id, next.id)
}

func TestB5ShareHiddenStayAlsoHidesDuplicatePhotoBytes(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	const stay = `{"title":"星原","type":"stay","date":"2026-12-01","stay":{"check_in_date":"2026-12-01","check_out_date":"2026-12-02"}}`
	id := textField(t, s.call(t, a, "createItem", book, stay, 201).body, "id")
	cover := uploadSharePhoto(t, s, a, book, "book", book, "own", 1)
	token := newShareToken(t, saveShare(t, s, a, book, 0, openShare))
	r := anonymousShare(t, s)
	r.cover(t, token, cover)
	duplicate := uploadSharePhoto(t, s, a, book, "item", id, "own", 1)
	b4Objects(t, s, 1)
	if cover.id == duplicate.id || !bytes.Equal(cover.file, duplicate.file) {
		t.Fatal("expected distinct references to one file")
	}
	hidden, _ := r.read(t, token, "", 200)
	wantFields(t, hidden, object{"cover_photo": nil})
	r.read(t, token, cover.id, 404)
	r.read(t, token, duplicate.id, 404)
	saveShare(t, s, a, book, 1, `{"include":{"stay_names":true}}`)
	r.cover(t, token, cover)
	r.allowed(t, token, duplicate)
}

func TestB5ShareExternalPhotoRechecksCurrentStayEvenInFinal(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	item := textField(t, s.call(t, a, "createItem", book, itineraryItem, 201).body, "id")
	p := uploadSharePhoto(t, s, a, book, "item", item, "external", 1)
	frozen := saveSnapshot(t, s, a, book)
	s.call(t, a, "setFinalSnapshot", book+"/"+frozen, "", 201)
	const input = `{"enabled":true,"mode":"final","include":{"external_photos":true}}`
	token := newShareToken(t, saveShare(t, s, a, book, 0, input))
	r := anonymousShare(t, s)
	check := func(status int) {
		t.Helper()
		data, _ := r.read(t, token, "", 200)
		entry := rowsOf(t, rowsOf(t, data, "days", 5)[0], "items", 1)[0]
		wantFields(t, entry, object{"id": item, "type": "other"})
		req := s.request(t, a, "getPublicPhoto", token+"/"+p.id, "")
		req.Method = http.MethodHead
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, req)
		shareHeaders(t, w.Header(), "HEAD photo", status)
		if w.Code != status || w.Body.Len() != 0 {
			t.Fatalf("HEAD returned %d with %d bytes, want %d with none", w.Code, w.Body.Len(), status)
		}
		if status == 200 {
			wantFields(t, entry, object{"photo": p.public(token)})
			r.allowed(t, token, p)
			if w.Header().Get("Content-Length") != strconv.Itoa(len(p.file)) || w.Header().Get("Content-Type") != "image/jpeg" {
				t.Fatal("HEAD did not describe the selected file")
			}
		} else {
			wantFields(t, entry, object{"photo": nil})
			r.read(t, token, p.id, 404)
			if w.Header().Get("Content-Disposition") != "" || w.Header().Get("Content-Type") != "application/json" {
				t.Fatal("HEAD disclosed file metadata")
			}
		}
	}
	check(200)
	const changed = `{"type":"stay","stay":{"check_in_date":"2026-12-01","check_out_date":"2026-12-02"}}`
	s.call(t, a, "patchItem", book+"/"+item, changed, 200, "If-Match", `"1"`)
	check(404)
	saveShare(t, s, a, book, 1, `{"include":{"stay_names":true}}`)
	check(200)
	saveShare(t, s, a, book, 2, `{"include":{"external_photos":false}}`)
	check(404)
}

func TestB6OwnPhotoUploadPublishesBookNameAndRetainsItOnReplay(t *testing.T) {
	s, owner, book, me := newItinerary(t)
	peer, _ := itineraryPeer(t, s, owner, book)
	s.call(t, owner, "patchMember", book+"/"+me, `{"name":"团团"}`, 200, "If-Match", `"1"`)
	form := b4Photo(t, "book", book)
	form.photo = object{"origin": "own"}
	upload := func() reply {
		t.Helper()
		return form.send(t, s, owner, "addPhoto", book, 201, "Idempotency-Key", "own-photo")
	}
	saved := upload()
	id := textField(t, saved.body, "id")
	credit := object{"origin": "own", "source_name": "团团", "author": "团团", "source_url": nil, "license": nil}
	wantFields(t, saved.body, object{"photo": credit, "uploaded_by_member_id": me})
	s.call(t, owner, "patchMember", book+"/"+me, `{"name":"阿树"}`, 200, "If-Match", `"2"`)
	wantReplay(t, saved, upload())
	wantFields(t, s.call(t, peer, "getAttachment", book+"/"+id, "", 200).body, object{"photo": credit})
	public := anonymousShare(t, s)
	token := newShareToken(t, saveShare(t, s, owner, book, 0, openShare))
	view, _ := public.read(t, token, "", 200)
	wantFields(t, view, object{"cover_photo": sharePhoto{id: id, source: credit}.public(token)})
	public.read(t, token, id, 200)
	for _, origin := range []string{"external", "ai_generated"} {
		form.photo = object{"origin": origin}
		wantInvalid(t, form.send(t, s, owner, "addPhoto", book, 400), "photo")
	}
	b4Objects(t, s, 1)
	shareLogs(t, s, token, me, book, id)
	t.Log("own upload used the original book name. Peer and public credits kept both names and null source_url and license after rename and replay")
}
