//go:build integration

package contract_test

import (
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
)

const slotRequest = `{"date":"2026-12-01","type":"stay","title":"雾川的住处","time":{"kind":"period","label":"晚上"},"decide_by":"2026-11-28","candidates":[{"name":"阿树"},{"name":"小禾","note":"星原","estimate":{"min":10000,"max":10000,"currency":"JPY"},"links":[{"label":"小禾","url":"https://example.org/2"}],"place":{"name":"小禾","address":"雾川 2 号"},"stay":{"check_in_date":"2026-12-01","check_out_date":"2026-12-02","room":"星原","guests":2}},{"name":"团团"}]}`

func slotRequestIDs(t *testing.T, s *site, a browser, book string) (string, []string) {
	t.Helper()
	created := s.call(t, a, "createItem", book, slotRequest, 201)
	wantFields(t, created.body, object{"undecided": true, "chosen_candidate_id": nil, "decide_by": "2026-11-28", "title": "雾川的住处", "version": 1})
	ids := []string{}
	for i, row := range rowsOf(t, created.body, "candidates", 3) {
		wantFields(t, row, object{"name": []string{"阿树", "小禾", "团团"}[i], "photo_ids": []any{}})
		ids = append(ids, textField(t, row, "id"))
	}
	return book + "/" + textField(t, created.body, "id"), ids
}

func selectID(id string) string {
	return fmt.Sprintf(`{"candidate_id":%q}`, id)
}

func candidateOrder(ids ...string) string {
	return `{"candidate_ids":["` + strings.Join(ids, `","`) + `"]}`
}

func TestCandidateHTTPAddPatchOrderChooseAndRemove(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	peer, _ := itineraryPeer(t, s, a, book)
	path, ids := slotRequestIDs(t, s, a, book)
	add := func() reply {
		return s.call(t, a, "addCandidate", path, `{"name":"星原"}`, 200, "If-Match", `"1"`, "Idempotency-Key", "option")
	}
	added := add()
	wantReplay(t, added, add())
	four := rowsOf(t, added.body, "candidates", 4)
	fourth := textField(t, four[3], "id")
	wantFields(t, four[3], object{"name": "星原"})
	stale := s.call(t, peer, "patchCandidate", path+"/"+fourth, `{"note":"小禾"}`, 409, "If-Match", `"1"`)
	wantProblem(t, stale, "version_conflict", object{"current": added.body})
	updated := s.call(t, peer, "patchCandidate", path+"/"+fourth, `{"note":"小禾"}`, 200, "If-Match", `"2"`)
	wantFields(t, rowsOf(t, updated.body, "candidates", 4)[3], object{"id": fourth, "note": "小禾", "name": "星原"})
	order := candidateOrder(fourth, ids[2], ids[1], ids[0])
	sorted := s.call(t, a, "orderCandidates", path, order, 200, "If-Match", `"3"`)
	for i, r := range rowsOf(t, sorted.body, "candidates", 4) {
		wantFields(t, r, object{"id": []string{fourth, ids[2], ids[1], ids[0]}[i]})
	}
	chosen := s.call(t, peer, "chooseCandidate", path, selectID(ids[1]), 200, "If-Match", `"4"`)
	wantFields(t, chosen.body, object{"version": 5, "title": "小禾", "note": "星原", "chosen_candidate_id": ids[1], "undecided": false,
		"estimate": four[1]["estimate"], "links": four[1]["links"], "place": four[1]["place"], "stay": four[1]["stay"]})
	edited := s.call(t, a, "patchCandidate", path+"/"+ids[1], `{"name":"星原","stay":{"room":"雾川"}}`, 200, "If-Match", `"5"`)
	wantFields(t, edited.body, object{"version": 6, "title": "星原"})
	wantFields(t, obj(t, edited.body["stay"]), object{"room": "雾川", "guests": 2})
	wantRule(t, s.call(t, a, "removeCandidate", path+"/"+ids[1], "", 422, "If-Match", `"6"`), "candidate_selected")
	removed := s.call(t, peer, "removeCandidate", path+"/"+fourth, "", 200, "If-Match", `"6"`)
	wantFields(t, removed.body, object{"version": 7, "title": "星原", "chosen_candidate_id": ids[1]})
	for i, r := range rowsOf(t, removed.body, "candidates", 3) {
		wantFields(t, r, object{"id": ids[2-i]})
	}
	undone := s.call(t, a, "revertChangeSet", book+"/"+removed.header.Get("X-Change-Set"), "", 200)
	wantFields(t, rowsOf(t, undone.body, "results", 1)[0], object{"outcome": "reverted", "reason": nil})
	wantFields(t, s.call(t, a, "getItem", path, "", 200).body, object{"version": 8, "candidates": edited.body["candidates"]})
}

func TestCandidateWritesRequireMemberCSRFParentAndVersion(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	outsider := s.login(t, "团团")
	other := textField(t, s.call(t, outsider, "createBook", "", exampleBook, 201).body, "id")
	_, foreign := slotRequestIDs(t, s, outsider, other)
	path, ids := slotRequestIDs(t, s, a, book)
	s.call(t, a, "chooseCandidate", path, selectID(ids[0]), 200, "If-Match", `"1"`)
	for _, q := range []identityRequest{
		{"addCandidate", path, `{"name":"星原"}`, `"2"`},
		{"patchCandidate", path + "/" + ids[1], `{"name":"团团"}`, `"2"`},
		{"removeCandidate", path + "/" + ids[2], "", `"2"`},
		{"orderCandidates", path, candidateOrder(ids[1], ids[2], ids[0]), `"2"`},
		{"chooseCandidate", path, selectID(ids[1]), `"2"`},
		{"cancelChoice", path, "", `"2"`},
	} {
		q.checkAccess(t, s, a, outsider)
		wantInvalid(t, s.call(t, a, q.op, q.ids, q.body, 400), "If-Match")
		s.call(t, a, q.op, q.ids, q.body, 409, "If-Match", `"1"`)
	}
	for _, q := range []identityRequest{
		{"patchCandidate", path + "/" + foreign[0], `{"name":"雾川"}`, `"2"`},
		{"removeCandidate", path + "/" + foreign[0], "", `"2"`},
		{"orderCandidates", path, candidateOrder(ids[2], foreign[0], ids[0]), `"2"`},
		{"chooseCandidate", path, selectID(foreign[0]), `"2"`},
	} {
		wantProblem(t, s.call(t, a, q.op, q.ids, q.body, 404, "If-Match", q.version), "not_found", nil)
	}
	wantProblem(t, b4Photo(t, "candidate", foreign[0]).send(t, s, a, "addPhoto", book, 404), "not_found", nil)
	f := b4Photo(t, "candidate", ids[0])
	f.photo["origin"] = "ai_generated"
	wantRule(t, f.send(t, s, a, "addPhoto", book, 422), "photo_origin_restricted")
	f.photo["origin"] = "external"
	f.send(t, s, a, "addPhoto", book, 201)
	s.call(t, a, "archiveBook", book, "", 200, "If-Match", `"1"`)
	wantProblem(t, s.call(t, a, "cancelChoice", path, "", 409, "If-Match", `"2"`), "book_archived", nil)
}

func TestCandidateConcurrentDecisionCannotReplacePeerChoice(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	peer, _ := itineraryPeer(t, s, a, book)
	path, ids := slotRequestIDs(t, s, a, book)
	replies := []*httptest.ResponseRecorder{httptest.NewRecorder(), httptest.NewRecorder()}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, who := range []browser{a, peer} {
		req := s.request(t, who, "chooseCandidate", path, selectID(ids[i]), "If-Match", `"1"`)
		wg.Go(func() { <-start; s.handler.ServeHTTP(replies[i], req) })
	}
	close(start)
	wg.Wait()
	first := 0
	if replies[1].Code == 200 {
		first = 1
	}
	won := s.check(t, "chooseCandidate", replies[first], 200)
	wantFields(t, won.body, object{"chosen_candidate_id": ids[first], "version": 2, "undecided": false})
	wantProblem(t, s.check(t, "chooseCandidate", replies[1-first], 409), "version_conflict", object{"current": won.body})
	wantFields(t, s.call(t, a, "getItem", path, "", 200).body, won.body)
}

func TestCandidateDecisionBookingAndLegLifecycles(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	peer, _ := itineraryPeer(t, s, a, book)
	previous := s.call(t, peer, "createItem", book, `{"title":"雾川","date":"2026-12-01","time":{"kind":"exact","start":"09:00"}}`, 201)
	path, ids := slotRequestIDs(t, s, a, book)
	item := strings.TrimPrefix(path, book+"/")
	route := itineraryRoute(textField(t, previous.body, "id"), item)
	leg := s.call(t, a, "upsertLeg", book, route, 201)
	booking := fmt.Sprintf(`{"title":"小禾","item_id":%q}`, item)
	wantRule(t, s.call(t, a, "createBooking", book, booking, 422), "item_undecided")
	wantRule(t, s.call(t, a, "patchItem", path, `{"needs_booking":true}`, 422, "If-Match", `"1"`), "item_undecided")
	s.call(t, a, "createBooking", book, strings.Replace(booking, item, ids[1], 1), 404)
	s.call(t, a, "chooseCandidate", path, selectID(ids[1]), 200, "If-Match", `"1"`)
	booked := s.call(t, peer, "createBooking", book, booking, 201)
	bookingState := func(who browser) object {
		row := rowsOf(t, s.call(t, who, "listBookings", book, "", 200).body, "items", 1)[0]
		wantFields(t, row, object{"id": booked.body["id"]})
		return row
	}
	wantFields(t, s.call(t, a, "getItem", path, "", 200).body, object{"version": 3, "booking_id": booked.body["id"], "needs_booking": true})
	reselect := s.call(t, peer, "chooseCandidate", path, selectID(ids[0]), 200, "If-Match", `"3"`)
	wantFields(t, reselect.body, object{"title": "阿树", "booking_id": nil, "needs_booking": false, "place": nil, "estimate": nil})
	wantFields(t, bookingState(a), object{"item_id": nil, "title": "小禾"})
	group := reselect.header.Get("X-Change-Set")
	restored := s.call(t, a, "revertChangeSet", book+"/"+group, "", 200)
	for _, r := range rowsOf(t, restored.body, "results", 2) {
		wantFields(t, r, object{"outcome": "reverted", "reason": nil})
	}
	after := s.call(t, a, "getItem", path, "", 200).body
	wantFields(t, after, object{"title": "小禾", "chosen_candidate_id": ids[1], "booking_id": booked.body["id"], "needs_booking": true})
	cancelled := s.call(t, a, "cancelChoice", path, "", 200, "If-Match", fmt.Sprintf(`"%.0f"`, after["version"]))
	wantFields(t, cancelled.body, object{"undecided": true, "booking_id": nil, "title": "雾川的住处", "needs_booking": false})
	day := s.call(t, a, "getDay", book+"/2026-12-01", "", 200).body
	wantFields(t, rowsOf(t, day, "legs", 1)[0], leg.body)
	wantFields(t, bookingState(peer), object{"item_id": nil, "title": "小禾"})
}

func TestCandidateChangesInActivityCompareAndSnapshotRestore(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	path, ids := slotRequestIDs(t, s, a, book)
	snap := saveSnapshot(t, s, a, book)
	updated := s.call(t, a, "patchCandidate", path+"/"+ids[2], `{"name":"星原"}`, 200, "If-Match", `"1"`)
	activity := itineraryChange(t, s, a, book, updated)
	op := rowsOf(t, activity, "ops", 1)[0]
	field := rowsOf(t, op, "fields", 1)[0]
	wantFields(t, field, object{"name": "candidates"})
	wantFields(t, rowsOf(t, field, "before", 3)[2], object{"name": "团团"})
	wantFields(t, rowsOf(t, field, "after", 3)[2], object{"name": "星原"})
	report := snapshotReport(t, s, a, book, snap, "", false)
	entry := snapshotEntry(t, rowsOf(t, report, "sections", 1)[0], "2026-12-01")
	wantFields(t, entry, object{"entity": "item", "change_set_id": updated.header.Get("X-Change-Set")})
	if !reflect.DeepEqual(rowsOf(t, entry, "fields", 1)[0], field) {
		t.Fatal("snapshot did not report the candidate delta")
	}
	added := b4Photo(t, "candidate", ids[1]).send(t, s, a, "addPhoto", book, 201)
	file := book + "/" + textField(t, added.body, "id")
	photoSnap := saveSnapshot(t, s, a, book)
	removed := s.call(t, a, "removeCandidate", path+"/"+ids[1], "", 200, "If-Match", `"2"`)
	s.call(t, a, "getAttachment", file, "", 404)
	wantFields(t, rowsOf(t, itineraryChange(t, s, a, book, removed), "ops", 2)[0], object{"entity": "attachment"})
	wantSnapshotRestore(t, s.call(t, a, "restoreSnapshot", book+"/"+photoSnap, `{"scopes":["itinerary"]}`, 200), 2)
	wantFields(t, s.call(t, a, "getAttachment", file, "", 200).body, object{"target": added.body["target"]})
	wantSnapshotEqual(t, s, a, book, photoSnap, "")
	wantSnapshotRestore(t, s.call(t, a, "restoreSnapshot", book+"/"+snap, `{"scopes":["itinerary"]}`, 200), 2)
	s.call(t, a, "getAttachment", file, "", 404)
	wantSnapshotEqual(t, s, a, book, snap, "")
}

func TestCandidatePhotosFollowDecisionExplicitCoverAndItemDeletion(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	path, ids := slotRequestIDs(t, s, a, book)
	first := b4Photo(t, "candidate", ids[1]).send(t, s, a, "addPhoto", book, 201)
	second := b4Photo(t, "candidate", ids[1]).send(t, s, a, "addPhoto", book, 201)
	unseen := b4Photo(t, "candidate", ids[0]).send(t, s, a, "addPhoto", book, 201)
	chosen := s.call(t, a, "chooseCandidate", path, selectID(ids[1]), 200, "If-Match", `"1"`)
	wantFields(t, chosen.body, object{"cover_photo_id": first.body["id"], "photo_ids": []any{first.body["id"], second.body["id"]}})
	selectCover := func(id any) string { return ledgerInput(t, object{"cover_photo_id": id}) }
	s.call(t, a, "patchItem", path, selectCover(unseen.body["id"]), 404, "If-Match", `"2"`)
	selected := s.call(t, a, "patchItem", path, selectCover(second.body["id"]), 200, "If-Match", `"2"`)
	wantFields(t, selected.body, object{"cover_photo_id": second.body["id"]})
	removed := s.call(t, a, "deleteItem", path, "", 204, "If-Match", `"3"`)
	for _, img := range []reply{first, second, unseen} {
		s.call(t, a, "getAttachment", book+"/"+textField(t, img.body, "id"), "", 404)
	}
	undo := s.call(t, a, "revertChangeSet", book+"/"+removed.header.Get("X-Change-Set"), "", 200)
	for _, r := range rowsOf(t, undo.body, "results", 5) {
		wantFields(t, r, object{"outcome": "reverted", "reason": nil})
	}
	wantFields(t, s.call(t, a, "getItem", path, "", 200).body, object{"cover_photo_id": second.body["id"], "candidates": selected.body["candidates"]})
	for _, img := range []reply{first, second, unseen} {
		wantFields(t, s.call(t, a, "getAttachment", book+"/"+textField(t, img.body, "id"), "", 200).body, object{"target": img.body["target"]})
	}
	s.call(t, a, "deleteAttachment", book+"/"+textField(t, second.body, "id"), "", 204, "If-Match", `"3"`)
	wantFields(t, s.call(t, a, "getItem", path, "", 200).body, object{"cover_photo_id": first.body["id"], "photo_ids": []any{first.body["id"]}})
}

func TestCandidateLaterPhotoBlocksUndoOfAdditionAndUndoOfRemovalRestoresBoth(t *testing.T) {
	s, a, book, _ := newItinerary(t)
	peer, _ := itineraryPeer(t, s, a, book)
	path, ids := slotRequestIDs(t, s, a, book)
	added := s.call(t, a, "addCandidate", path, `{"name":"星原"}`, 200, "If-Match", `"1"`)
	fourth := textField(t, rowsOf(t, added.body, "candidates", 4)[3], "id")
	photo := b4Photo(t, "candidate", fourth).send(t, s, peer, "addPhoto", book, 201)
	file := book + "/" + textField(t, photo.body, "id")
	skipped := s.call(t, a, "revertChangeSet", book+"/"+added.header.Get("X-Change-Set"), "", 200)
	wantFields(t, rowsOf(t, skipped.body, "results", 1)[0], object{"outcome": "skipped", "reason": "changed_since"})
	s.call(t, peer, "getAttachment", file, "", 200)
	removed := s.call(t, peer, "removeCandidate", path+"/"+fourth, "", 200, "If-Match", `"2"`)
	s.call(t, peer, "getAttachment", file, "", 404)
	reverted := s.call(t, a, "revertChangeSet", book+"/"+removed.header.Get("X-Change-Set"), "", 200)
	for _, r := range rowsOf(t, reverted.body, "results", 2) {
		wantFields(t, r, object{"outcome": "reverted", "reason": nil})
	}
	s.call(t, peer, "getAttachment", file, "", 200)
	rows := rowsOf(t, s.call(t, peer, "getItem", path, "", 200).body, "candidates", 4)
	wantFields(t, rows[3], object{"id": fourth, "photo_ids": []any{photo.body["id"]}})
	wantFields(t, rows[0], object{"id": ids[0], "photo_ids": []any{}})
}
