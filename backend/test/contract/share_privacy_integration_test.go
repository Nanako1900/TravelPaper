//go:build integration

package contract_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func (r shareReader) deniedPhoto(t *testing.T, token string, p sharePhoto) {
	t.Helper()
	r.read(t, token, p.id, 404)
	req := r.s.request(t, r.user, "getPublicPhoto", token+"/"+p.id, "")
	req.Method = http.MethodHead
	w := httptest.NewRecorder()
	r.s.handler.ServeHTTP(w, req)
	shareHeaders(t, w.Header(), "HEAD photo", 404)
	if w.Code != 404 || w.Body.Len() != 0 || w.Header().Get("Content-Disposition") != "" || w.Header().Get("Content-Type") != "application/json" {
		t.Fatal("HEAD disclosed a hidden photo")
	}
}

func TestB7ShareNeverGrantsExternalOrGeneratedGETOrHEAD(t *testing.T) {
	s, owner, book, _ := newItinerary(t)
	peer, _ := itineraryPeer(t, s, owner, book)
	hidden := []sharePhoto{
		uploadSharePhoto(t, s, owner, book, "book", book, "external", 1),
		uploadSharePhoto(t, s, owner, book, "day", "2026-12-01", "ai_generated", 2),
	}
	snapshot := saveSnapshot(t, s, owner, book)
	s.call(t, owner, "setFinalSnapshot", book+"/"+snapshot, "", 201)
	r := anonymousShare(t, s)
	for i, mode := range []string{"live", "final"} {
		saved := saveShare(t, s, owner, book, i, ledgerInput(t, object{"enabled": true, "mode": mode, "include": object{"stay_names": true}}))
		token := textField(t, saved.body, "token")
		view, raw := r.read(t, token, "", 200)
		wantFields(t, view, object{"cover_photo": nil, "mode": mode})
		wantFields(t, rowsOf(t, view, "days", 5)[0], object{"photo": nil})
		for _, p := range hidden {
			exportExcludes(t, raw, []string{p.id, textField(t, p.source, "source_url"), textField(t, p.source, "origin")})
			r.deniedPhoto(t, token, p)
			member := b4Download(t, s, peer, book+"/"+p.id, "getAttachmentContent", "image/jpeg", `inline; filename="image.jpg"`)
			if !bytes.Equal(member, p.file) {
				t.Fatal("member lost access to the illustration")
			}
		}
	}
}

func TestB7ShareCandidateSelectionAndReversionControlBothImageMethods(t *testing.T) {
	s, owner, book, _ := newItinerary(t)
	peer, _ := itineraryPeer(t, s, owner, book)
	const input = `{"title":"雾川","date":"2026-12-01","type":"food","decide_by":"2026-11-30","candidates":[{"name":"星原"},{"name":"示例之旅","note":"雾川"}]}`
	slot := s.call(t, owner, "createItem", book, input, 201).body
	item := textField(t, slot, "id")
	candidates := rowsOf(t, slot, "candidates", 2)
	a, b := textField(t, candidates[0], "id"), textField(t, candidates[1], "id")
	one := uploadSharePhoto(t, s, owner, book, "candidate", a, "own", 1)
	two := uploadSharePhoto(t, s, owner, book, "candidate", b, "own", 2)
	token := newShareToken(t, saveShare(t, s, owner, book, 0, openShare))
	r := anonymousShare(t, s)
	check := func(chosen *sharePhoto) {
		t.Helper()
		view, raw := r.read(t, token, "", 200)
		exportExcludes(t, raw, []string{a, b, "candidates", "decide_by", "chosen_candidate_id", "2026-11-30", one.id, textField(t, one.source, "source_url")})
		entry := rowsOf(t, rowsOf(t, view, "days", 5)[0], "items", 1)[0]
		r.deniedPhoto(t, token, one)
		if chosen == nil {
			wantFields(t, entry, object{"title": "雾川", "undecided": true, "note": nil, "photo": nil})
			r.deniedPhoto(t, token, two)
			return
		}
		wantFields(t, entry, object{"title": "示例之旅", "note": "雾川", "photo": chosen.public(token)})
		r.allowed(t, token, *chosen)
	}
	check(nil)
	choice := s.call(t, peer, "chooseCandidate", book+"/"+item, ledgerInput(t, object{"candidate_id": b}), 200, "If-Match", `"1"`)
	check(&two)
	snapshotUndo(t, s, peer, book, choice, 1)
	check(nil)
}
