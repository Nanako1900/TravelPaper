//go:build integration

package contract_test

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func snapshotItemInput(from, item string) string {
	return fmt.Sprintf(`{"from":%q,"entity":"item","entity_id":%q}`, from, item)
}

func snapshotGroupInput(group string) string {
	return fmt.Sprintf(`{"change_set_id":%q}`, group)
}

func TestSnapshotSessionCSRFAndArchivedAccess(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	outside := s.login(t, "团团")
	other := s.call(t, outside, "createBook", "", exampleBook, 201)
	s.call(t, outside, "getBook", textField(t, other.body, "id"), "", 200)
	from := saveSnapshot(t, s, a, id)
	item := s.call(t, a, "createItem", id, itineraryItem, 201)
	group := item.header.Get("X-Change-Set")
	path := id + "/" + from
	requests := []identityRequest{
		{"listSnapshots", id, "", ""},
		{"createSnapshot", id, manualSnapshotInput, ""},
		{"setFinalSnapshot", path, "", ""},
		{"compareVersions", id + "?from=" + from, "", ""},
		{"restoreSnapshot", path, "", ""},
		{"restoreDifference", id, snapshotItemInput(from, textField(t, item.body, "id")), `"1"`},
		{"restoreDifference", id, snapshotGroupInput(group), ""},
	}
	for _, q := range requests {
		q.checkAccess(t, s, a, outside)
	}
	s.call(t, a, "archiveBook", id, "", 200, "If-Match", `"1"`)
	for _, q := range requests {
		method, _ := s.route(t, q.op)
		if method == "GET" {
			s.call(t, a, q.op, q.ids, q.body, 200)
			continue
		}
		var headers []string
		if q.version != "" {
			headers = []string{"If-Match", q.version}
		}
		wantProblem(t, s.call(t, a, q.op, q.ids, q.body, 409, headers...), "book_archived", nil)
	}
}

func TestSnapshotIDsAndRestoreTargetsStayWithinBook(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	foreign := textField(t, s.call(t, a, "createBook", "", exampleBook, 201).body, "id")
	remote := s.call(t, a, "createItem", foreign, itineraryItem, 201)
	item := s.call(t, a, "createItem", id, itineraryItem, 201)
	from, other := saveSnapshot(t, s, a, id), saveSnapshot(t, s, a, foreign)
	localID, remoteID := textField(t, item.body, "id"), textField(t, remote.body, "id")
	for _, q := range []identityRequest{
		{"listSnapshots", id + "?cursor=" + other, "", ""},
		{"setFinalSnapshot", id + "/" + other, "", ""},
		{"compareVersions", id + "?from=" + other, "", ""},
		{"compareVersions", id + "?from=" + from + "&to=" + other, "", ""},
		{"restoreSnapshot", id + "/" + other, "", ""},
		{"restoreDifference", id, snapshotGroupInput(remote.header.Get("X-Change-Set")), ""},
		{"restoreDifference", id, snapshotItemInput(other, localID), `"1"`},
		{"restoreDifference", id, snapshotItemInput(from, remoteID), `"1"`},
	} {
		var headers []string
		if q.version != "" {
			headers = []string{"If-Match", q.version}
		}
		wantProblem(t, s.call(t, a, q.op, q.ids, q.body, 404, headers...), "not_found", nil)
	}
	wantFields(t, s.call(t, a, "getItem", id+"/"+localID, "", 200).body, item.body)
	wantFields(t, s.call(t, a, "getItem", foreign+"/"+remoteID, "", 200).body, remote.body)
	rowsOf(t, s.call(t, a, "listChanges", id, "", 200).body, "items", 3)
}

func TestSnapshotQueryValidation(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	from := saveSnapshot(t, s, a, id)
	query := "?from=" + from
	for _, tc := range []struct{ op, query, field string }{
		{"listSnapshots", "?cursor=", "cursor"},
		{"listSnapshots", "?limit=101", "limit"},
		{"compareVersions", "", "from"},
		{"compareVersions", "?from=now", "from"},
		{"compareVersions", query + "&from=" + from, "from"},
		{"compareVersions", query + "&to=", "to"},
		{"compareVersions", query + "&to=now&to=" + from, "to"},
		{"compareVersions", query + "&via_ai_only=1", "via_ai_only"},
		{"compareVersions", query + "&via_ai_only=true&via_ai_only=false", "via_ai_only"},
	} {
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, s.request(t, a, tc.op, id+tc.query, ""))
		s.queryError(t, w, tc.field)
	}
}

func TestSnapshotWriteValidationAndAppendRejection(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	from := saveSnapshot(t, s, a, id)
	path := id + "/" + from
	item := s.call(t, a, "createItem", id, itineraryItem, 201)
	group := item.header.Get("X-Change-Set")
	entry := snapshotItemInput(from, textField(t, item.body, "id"))
	for _, q := range []identityRequest{
		{"createSnapshot", id, manualSnapshotInput, ""},
		{"setFinalSnapshot", path, "", ""},
		{"restoreSnapshot", path, "", ""},
		{"restoreDifference", id, entry, `"1"`},
	} {
		headers := []string{"X-Change-Set", group}
		if q.version != "" {
			headers = append(headers, "If-Match", q.version)
		}
		wantInvalid(t, s.call(t, a, q.op, q.ids, q.body, 400, headers...), "X-Change-Set")
	}
	for _, in := range []string{`{}`, `{"name":null}`, `{"name":" "}`, fmt.Sprintf(`{"name":%q}`, strings.Repeat("雾", 81))} {
		wantInvalid(t, s.call(t, a, "createSnapshot", id, in, 400), "name")
	}
	wantInvalid(t, s.call(t, a, "setFinalSnapshot", path, `{"name":null}`, 400), "name")
	for _, scopes := range []string{`[]`, `null`, `["itinerary","itinerary"]`, `["items"]`} {
		wantInvalid(t, s.call(t, a, "restoreSnapshot", path, `{"scopes":`+scopes+`}`, 400), "scopes")
	}
	for _, tc := range []struct{ input, field string }{
		{entry, "If-Match"},
		{strings.TrimSuffix(entry, "}") + `,"field":"version"}`, "field"},
		{strings.TrimSuffix(entry, "}") + fmt.Sprintf(`,"change_set_id":%q}`, group), "change_set_id"},
		{fmt.Sprintf(`{"from":%q,"entity":"day","date":"2026-12-32"}`, from), "date"},
	} {
		wantInvalid(t, s.call(t, a, "restoreDifference", id, tc.input, 400), tc.field)
	}
	wantInvalid(t, s.call(t, a, "restoreDifference", id, entry, 400, "If-Match", "1"), "If-Match")
	wantInvalid(t, s.call(t, a, "restoreDifference", id, snapshotGroupInput(group), 400, "If-Match", `"1"`), "If-Match")
	rowsOf(t, s.call(t, a, "listChanges", id, "", 200).body, "items", 3)
	rowsOf(t, s.call(t, a, "listSnapshots", id, "", 200).body, "items", 2)
}
