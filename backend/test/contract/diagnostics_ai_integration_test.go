//go:build integration

package contract_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestSnapshotFailureLeavesNeitherMarkerNorGroup(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	before := s.call(t, a, "listChanges", id, "", 200).body
	_, err := s.pool.Exec(t.Context(), "ALTER TABLE tp_snapshots ADD CONSTRAINT test_snapshot_failure CHECK(false) NOT VALID")
	testdb.Require(t, err)
	s.logs.Reset()
	r := s.call(t, a, "createSnapshot", id, manualSnapshotInput, 500)
	restDiagnostic(t, s, a, id, r, object{"modules": []any{"changes", "storage"}, "steps": []any{"write book", "add snapshot"}, "sqlstate": "23514", "db_message": "check violation"})
	wantFields(t, s.call(t, a, "listChanges", id, "", 200).body, before)
	rowsOf(t, s.call(t, a, "listSnapshots", id, "", 200).body, "items", 0)
}

func TestHistoryFailureIdentifiesWhichCalculationFailed(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	from := saveSnapshot(t, s, a, id)
	// Corrupt a single current value in this test's isolated schema.
	_, err := s.pool.Exec(t.Context(), `UPDATE tp_books SET data=data - 'start_date' WHERE book_id=$1`, id)
	testdb.Require(t, err)
	s.logs.Reset()
	r := s.call(t, a, "compareVersions", id+"?from="+from, "", 500)
	restDiagnostic(t, s, a, id, r, object{"modules": []any{"changes", "storage", "history", "ledger"},
		"steps": []any{"read snapshots", "evaluate changes", "compare budgets", "read budget dates"}, "reason": "invalid argument"}, from)
}

func TestOAuthFailureLogsClientRegistrationStepWithoutMetadata(t *testing.T) {
	s := devSite(t)
	_, err := s.pool.Exec(t.Context(), "ALTER TABLE tp_oauth_clients ADD CONSTRAINT test_client_failure CHECK(false)")
	testdb.Require(t, err)
	input := `{"client_name":"示例之旅","redirect_uris":["http://127.0.0.1:9042/callback"],"token_endpoint_auth_method":"none"}`
	r := httptest.NewRequestWithContext(t.Context(), "POST", "/oauth/register", strings.NewReader(input))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
	var problem object
	testdb.Require(t, json.Unmarshal(w.Body.Bytes(), &problem))
	if w.Code != 500 || len(problem) != 1 || problem["error"] != "server_error" || w.Header().Get("X-Request-ID") == "" {
		t.Fatalf("expected a generic OAuth error, got status %d", w.Code)
	}
	checkErrorLog(t, s, w.Header().Get("X-Request-ID"), object{"operation": "handle oauth request", "modules": []any{"oauth", "session"},
		"steps": []any{"register client", "register public client"}, "sqlstate": "23514", "db_message": "check violation"}, returnAddress)
	var count int
	testdb.Require(t, s.pool.QueryRow(t.Context(), "SELECT count(*) FROM tp_oauth_clients").Scan(&count))
	if count != 0 {
		t.Fatal("partial registration")
	}
}

func TestMCPPageFailureLogsToolAndRollsBackEntireWrite(t *testing.T) {
	v := visit(t)
	before := v.call(t, v.owner, "listChanges", v.book, "", 200).body
	versions := v.call(t, v.owner, "listSnapshots", v.book, "", 200).body
	_, err := v.pool.Exec(t.Context(), "ALTER TABLE tp_pages ADD CONSTRAINT test_page_failure CHECK(false)")
	testdb.Require(t, err)
	out := v.tool(t, "upsert_page", object{"book_id": v.book, "title": "星原", "body_md": "雾川"}, "internal")
	wantFields(t, obj(t, out["error"]), object{"message": "internal error", "details": object{}})
	rowsOf(t, v.tool(t, "list_pages", object{"book_id": v.book}, ""), "items", 0)
	v.local.Close()
	checkErrorLog(t, v.site, "", object{"operation": "handle tool", "modules": []any{"mcp", "changes", "storage"},
		"steps": []any{"call upsert_page", "write book", "insert entity"}, "sqlstate": "23514", "db_message": "check violation"},
		v.access, v.refresh, v.owner.token, v.owner.csrf, v.book, returnAddress)
	wantFields(t, v.call(t, v.owner, "listChanges", v.book, "", 200).body, before)
	wantFields(t, v.call(t, v.owner, "listSnapshots", v.book, "", 200).body, versions)
}
