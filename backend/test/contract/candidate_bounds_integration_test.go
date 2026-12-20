//go:build integration

package contract_test

import (
	"strings"
	"testing"
)

func TestCandidateStayBoundsProtectUnselectedCheckout(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	path, ids := slotRequestIDs(t, s, a, book)
	tooShort := func() {
		t.Helper()
		wantRule(t, s.call(t, a, "patchBook", book, `{"end_date":"2026-12-01"}`, 422, "If-Match", `"1"`), "date_outside_book")
	}
	tooShort()
	// The chosen option has no stay. The middle option still checks out on day two.
	s.call(t, a, "chooseCandidate", path, selectID(ids[0]), 200, "If-Match", `"1"`)
	tooShort()
	short := s.call(t, a, "patchBook", book, `{"end_date":"2026-12-02"}`, 200, "If-Match", `"1"`)
	wantFields(t, short.body, object{"version": 2, "end_date": "2026-12-02"})
	switched := s.call(t, a, "chooseCandidate", path, selectID(ids[1]), 200, "If-Match", `"2"`)
	wantFields(t, obj(t, switched.body["stay"]), object{"check_out_date": "2026-12-02"})
}

func TestCandidateStayBoundsProtectCheckoutRestoredByCancel(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	const in = `{"type":"stay","date":"2026-12-01","title":"雾川","stay":{"check_in_date":"2026-12-01","check_out_date":"2026-12-04"},"candidates":[{"name":"阿树"},{"name":"小禾"}]}`
	created := s.call(t, a, "createItem", book, in, 201)
	path := book + "/" + textField(t, created.body, "id")
	id := textField(t, rowsOf(t, created.body, "candidates", 2)[0], "id")
	choice := s.call(t, a, "chooseCandidate", path, selectID(id), 200, "If-Match", `"1"`)
	wantFields(t, choice.body, object{"stay": nil, "undecided": false})
	wantRule(t, s.call(t, a, "patchBook", book, `{"end_date":"2026-12-03"}`, 422, "If-Match", `"1"`), "date_outside_book")
	s.call(t, a, "patchBook", book, `{"end_date":"2026-12-04"}`, 200, "If-Match", `"1"`)
	cancelled := s.call(t, a, "cancelChoice", path, "", 200, "If-Match", `"2"`)
	wantFields(t, obj(t, cancelled.body["stay"]), object{"check_out_date": "2026-12-04"})
}

func TestCandidatePhotoBoundsRequireCandidateEvenAfterChoosing(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	path, ids := slotRequestIDs(t, s, a, book)
	itemPhoto := b4Photo(t, "item", strings.TrimPrefix(path, book+"/"))
	wantInvalid(t, itemPhoto.send(t, s, a, "addPhoto", book, 400), "target")
	s.call(t, a, "chooseCandidate", path, selectID(ids[1]), 200, "If-Match", `"1"`)
	wantInvalid(t, itemPhoto.send(t, s, a, "addPhoto", book, 400), "target")
	b4Objects(t, s, 0)
	picture := b4Photo(t, "candidate", ids[1]).send(t, s, a, "addPhoto", book, 201)
	current := s.call(t, a, "getItem", path, "", 200)
	wantFields(t, current.body, object{"cover_photo_id": picture.body["id"], "photo_ids": []any{picture.body["id"]}})
}

func TestCandidatePhotoBoundsPreserveExistingHighlightCoverAndItsUndo(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	created := s.call(t, a, "createItem", book, `{"date":"2026-12-01","title":"星原","type":"sight","highlight":true}`, 201)
	item := textField(t, created.body, "id")
	path := book + "/" + item
	photos := b4Photo(t, "item", item)
	first := photos.send(t, s, a, "addPhoto", book, 201)
	second := photos.send(t, s, a, "addPhoto", book, 201)
	cover := textField(t, second.body, "id")
	body := ledgerInput(t, object{"cover_photo_id": cover, "candidates": []object{{"name": "阿树"}, {"name": "小禾"}}})
	slot := s.call(t, a, "patchItem", path, body, 200, "If-Match", `"1"`)
	wantFields(t, slot.body, object{"cover_photo_id": cover, "highlight": true})
	choice := textField(t, rowsOf(t, slot.body, "candidates", 2)[0], "id")
	selected := s.call(t, a, "chooseCandidate", path, selectID(choice), 200, "If-Match", `"2"`)
	wantFields(t, selected.body, object{"cover_photo_id": nil, "highlight": true})

	// A photo that belonged to the slot before it had alternatives remains
	// accessible by ID, including delete and restore while a choice is active.
	file := book + "/" + cover
	wantFields(t, s.call(t, a, "getAttachment", file, "", 200).body, object{"target": second.body["target"]})
	deleted := s.call(t, a, "deleteAttachment", file, "", 204, "If-Match", `"1"`)
	s.call(t, a, "getAttachment", file, "", 404)
	undo := s.call(t, a, "revertChangeSet", book+"/"+deleted.header.Get("X-Change-Set"), "", 200)
	wantFields(t, rowsOf(t, undo.body, "results", 1)[0], object{"outcome": "reverted", "reason": nil})
	wantFields(t, s.call(t, a, "getAttachment", file, "", 200).body, object{"version": 3, "target": second.body["target"]})
	old := s.call(t, a, "cancelChoice", path, "", 200, "If-Match", `"3"`)
	wantFields(t, old.body, object{"highlight": true, "cover_photo_id": cover, "photo_ids": []any{first.body["id"], cover}})
}
