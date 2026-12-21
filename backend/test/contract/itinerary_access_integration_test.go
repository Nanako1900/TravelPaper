//go:build integration

package contract_test

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	itineraryItem    = `{"date":"2026-12-01","title":"雾川"}`
	itineraryBooking = `{"title":"星原"}`
)

func newItinerary(t *testing.T) (*site, browser, string, string) {
	t.Helper()
	s := devSite(t)
	a := s.login(t, "阿树")
	book := s.call(t, a, "createBook", "", exampleBook, 201)
	return s, a, textField(t, book.body, "id"), textField(t, book.body, "me")
}

func itineraryPeer(t *testing.T, s *site, a browser, book string) (browser, string) {
	t.Helper()
	b := s.login(t, "小禾")
	joined := s.call(t, b, "acceptInvite", openInvite(t, s, a, book), "", 201)
	return b, textField(t, joined.body, "member_id")
}

func itineraryRoute(from, to string) string {
	return fmt.Sprintf(`{"date":"2026-12-01","from_item_id":%q,"to_item_id":%q,"mode":"walk"}`, from, to)
}

// Keep each target valid at the same time, including separate claimed,
// unclaimed and deleted bookings for the corresponding actions.
func itineraryRequests(t *testing.T, s *site, a browser, id string) []identityRequest {
	t.Helper()
	first := s.call(t, a, "createItem", id, itineraryItem, 201)
	second := s.call(t, a, "createItem", id, itineraryItem, 201)
	from := textField(t, first.body, "id")
	item := id + "/" + from
	route := itineraryRoute(from, textField(t, second.body, "id"))
	leg := id + "/" + textField(t, s.call(t, a, "upsertLeg", id, route, 201).body, "id")
	add := func() string {
		t.Helper()
		return id + "/" + textField(t, s.call(t, a, "createBooking", id, itineraryBooking, 201).body, "id")
	}
	booking, assigned := add(), add()
	s.call(t, a, "claimBooking", assigned, "", 200, "If-Match", `"1"`)
	s.call(t, a, "deleteBooking", add(), "", 204, "If-Match", `"1"`)
	trash := rowsOf(t, s.call(t, a, "listTrash", id, "", 200).body, "items", 1)[0]
	return []identityRequest{
		{"getCompleteness", id, "", ""},
		{"listDays", id, "", ""}, {"getDay", id + "/2026-12-01", "", ""},
		{"patchDay", id + "/2026-12-01", `{"city":"雾川"}`, `"0"`},
		{"createItem", id, itineraryItem, ""}, {"getItem", item, "", ""},
		{"patchItem", item, `{"title":"星原"}`, `"1"`}, {"deleteItem", item, "", `"1"`},
		{"moveItem", item, `{"date":"2026-12-02"}`, `"1"`},
		{"upsertLeg", id, route, `"1"`}, {"patchLeg", leg, `{"minutes":30}`, `"1"`}, {"deleteLeg", leg, "", `"1"`},
		{"listBookings", id, "", ""}, {"createBooking", id, itineraryBooking, ""},
		{"patchBooking", booking, `{"status":"dropped"}`, `"1"`}, {"deleteBooking", booking, "", `"1"`},
		{"claimBooking", booking, "", `"1"`}, {"unclaimBooking", assigned, "", `"2"`}, {"markBookingBooked", booking, "", `"1"`},
		{"listChanges", id, "", ""}, {"getChangeSet", id + "/" + first.header.Get("X-Change-Set"), "", ""},
		{"listTrash", id, "", ""}, {"restoreTrashEntry", id + "/" + textField(t, trash, "id"), "", ""},
	}
}

func TestItinerarySessionCSRFAndCrossBookIsolation(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	outside := s.login(t, "团团")
	other := s.call(t, outside, "createBook", "", exampleBook, 201)
	s.call(t, outside, "getBook", textField(t, other.body, "id"), "", 200)
	for _, q := range itineraryRequests(t, s, a, id) {
		q.checkAccess(t, s, a, outside)
		if q.version != "" {
			wantInvalid(t, s.call(t, a, q.op, q.ids, q.body, 400), "If-Match")
		}
	}
}

func TestItineraryArchivedBookKeepsReadsAndRejectsWrites(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	requests := itineraryRequests(t, s, a, id)
	s.call(t, a, "archiveBook", id, "", 200, "If-Match", `"1"`)
	for _, q := range requests {
		t.Run(q.op, func(t *testing.T) {
			method, _ := s.route(t, q.op)
			if method == "GET" {
				s.call(t, a, q.op, q.ids, q.body, 200)
				return
			}
			var headers []string
			if q.version != "" {
				headers = []string{"If-Match", q.version}
			}
			wantProblem(t, s.call(t, a, q.op, q.ids, q.body, 409, headers...), "book_archived", nil)
		})
	}
}

func TestItineraryReferencesMustBelongToThisBook(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	other := s.call(t, a, "createBook", "", exampleBook, 201)
	foreignBook := textField(t, other.body, "id")
	member := textField(t, other.body, "me")
	foreign := s.call(t, a, "createItem", foreignBook, itineraryItem, 201)
	otherItem := textField(t, foreign.body, "id")
	first := s.call(t, a, "createItem", id, itineraryItem, 201)
	item := textField(t, first.body, "id")
	path := id + "/" + item
	for _, q := range []identityRequest{
		{"getItem", id + "/" + otherItem, "", ""},
		{"getChangeSet", id + "/" + foreign.header.Get("X-Change-Set"), "", ""},
		{"listChanges", id + "?cursor=" + foreign.header.Get("X-Change-Set"), "", ""},
		{"createBooking", id, fmt.Sprintf(`{"title":"星原","assignee_member_id":%q}`, member), ""},
		{"createBooking", id, fmt.Sprintf(`{"title":"星原","item_id":%q}`, otherItem), ""},
	} {
		wantProblem(t, s.call(t, a, q.op, q.ids, q.body, 404), "not_found", nil)
	}
	patch := fmt.Sprintf(`{"participant_ids":[%q]}`, member)
	wantProblem(t, s.call(t, a, "patchItem", path, patch, 404, "If-Match", `"1"`), "not_found", nil)
	target := fmt.Sprintf(`{"date":"2026-12-01","after_item_id":%q}`, otherItem)
	wantRule(t, s.call(t, a, "moveItem", path, target, 422, "If-Match", `"1"`), "invalid_move_target")
	wantRule(t, s.call(t, a, "upsertLeg", id, itineraryRoute(item, otherItem), 422), "invalid_leg_endpoints")
	wantFields(t, s.call(t, a, "getItem", path, "", 200).body, first.body)
	rowsOf(t, s.call(t, a, "listBookings", id, "", 200).body, "items", 0)
	rowsOf(t, s.call(t, a, "listChanges", id, "", 200).body, "items", 2)
}

func TestItineraryConcurrentEditsReportTheCommittedItem(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	first := s.call(t, a, "createItem", id, itineraryItem, 201)
	path := id + "/" + textField(t, first.body, "id")
	type edit struct {
		writer       browser
		member, note string
		response     *httptest.ResponseRecorder
	}
	edits := []edit{{a, me, "示例之旅·雾川", httptest.NewRecorder()}, {b, peer, "示例之旅·星原", httptest.NewRecorder()}}
	ready, start, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	for _, e := range edits {
		wantFields(t, s.call(t, e.writer, "getItem", path, "", 200).body, first.body)
		req := s.request(t, e.writer, "patchItem", path, fmt.Sprintf(`{"note":%q}`, e.note), "If-Match", `"1"`)
		go func() {
			ready <- struct{}{}
			<-start
			s.handler.ServeHTTP(e.response, req)
			done <- struct{}{}
		}()
	}
	<-ready
	<-ready
	close(start)
	<-done
	<-done
	win, lose := edits[0], edits[1]
	if lose.response.Code == 200 {
		win, lose = lose, win
	}
	saved := s.check(t, "patchItem", win.response, 200)
	wantFields(t, saved.body, object{"version": 2, "updated_by_member_id": win.member, "note": win.note})
	wantProblem(t, s.check(t, "patchItem", lose.response, 409), "version_conflict", object{"current": saved.body})
	wantFields(t, s.call(t, lose.writer, "getItem", path, "", 200).body, saved.body)
	latest := rowsOf(t, s.call(t, lose.writer, "listChanges", id+"?limit=1", "", 200).body, "items", 1)[0]
	wantFields(t, latest, object{"id": saved.header.Get("X-Change-Set"), "op_count": 1})
	for _, e := range edits {
		for _, value := range []string{e.writer.token, e.writer.csrf, e.note} {
			if strings.Contains(s.logs.String(), value) {
				t.Fatal("credentials or item text appeared in request logs")
			}
		}
	}
}
