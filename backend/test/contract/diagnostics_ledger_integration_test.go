//go:build integration

package contract_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func restDiagnostic(t *testing.T, s *site, a browser, id string, r reply, want object, private ...string) {
	t.Helper()
	wantFields(t, obj(t, r.body["error"]), object{"code": "internal", "message": "internal error", "details": object{}})
	if r.header.Get("X-Request-ID") == "" {
		t.Fatal("missing response request ID")
	}
	checkErrorLog(t, s, r.header.Get("X-Request-ID"), want, append(private, a.csrf, a.token, id)...)
}

func checkErrorLog(t *testing.T, s *site, requestID string, want object, private ...string) {
	t.Helper()
	logs := s.logs.String()
	for _, secret := range append(private, "阿树", "星原", "雾川", "示例之旅") {
		if strings.Contains(logs, secret) {
			t.Fatal("private data in diagnostic")
		}
	}
	var event object
	var logged string
	access := map[string]bool{}
	for line := range strings.SplitSeq(strings.TrimSpace(logs), "\n") {
		var fields object
		testdb.Require(t, json.Unmarshal([]byte(line), &fields))
		if fields["msg"] == "access" {
			access[textField(t, fields, "request_id")] = true
		}
		if fields["level"] != "ERROR" {
			continue
		}
		if event != nil {
			t.Fatal("duplicate diagnostic")
		}
		event, logged = fields, line
		wantFields(t, fields, want)
		for field := range fields {
			switch field {
			case "time", "level", "msg", "request_id", "route", "operation", "module", "modules", "step", "steps", "reason", "error_type", "sqlstate", "db_message":
			default:
				t.Fatal("unexpected error log field")
			}
		}
	}
	id := textField(t, event, "request_id")
	if !access[id] || requestID != "" && requestID != id {
		t.Fatal("diagnostic lacks matching request")
	}
	t.Log(logged)
}

func TestLedgerInvalidStoredExpenseFailsWithoutPartialCSVOrDataInLogs(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	expense := s.call(t, a, "createExpense", id, personalExpense, 201)
	key := textField(t, expense.body, "id")
	// Only this test's isolated schema. The normal API rejects this shape.
	var description string
	err := s.pool.QueryRow(t.Context(), `UPDATE tp_expenses SET data=jsonb_set(data,'{payers,0,amount}', '42'::jsonb) WHERE entity_key=$1 RETURNING data->>'description'`, key).Scan(&description)
	testdb.Require(t, err)
	if description != "星原" {
		t.Fatal("missing private description")
	}
	for _, op := range []string{"listExpenses", "getExpense", "exportExpensesCSV"} {
		path := id
		if op == "getExpense" {
			path += "/" + key
		}
		s.logs.Reset()
		r := s.call(t, a, op, path, "", 500)
		if r.header.Get("Content-Disposition") != "" {
			t.Fatal("error sent with download headers")
		}
		restDiagnostic(t, s, a, id, r, object{
			"modules": []any{"changes", "storage", "expenses"}, "steps": []any{"read book", "evaluate changes", "read expense"}, "reason": "invalid argument",
		}, key)
	}
}

func TestLedgerFailedPaymentWritesLogStorageStepAndRollback(t *testing.T) {
	s, a, id, me := newItinerary(t)
	_, peer := itineraryPeer(t, s, a, id)
	for _, q := range []struct{ table, op, path, body string }{
		{"tp_rates", "setRate", id + "/JPY", ledgerRate},
		{"tp_transfers", "markTransferSent", id, ledgerTransfer(me, peer, 100)},
	} {
		// A failing CHECK in the isolated database exercises the actual SQL writer.
		_, err := s.pool.Exec(t.Context(), "ALTER TABLE "+q.table+" ADD CONSTRAINT test_payment_failure CHECK (false)")
		testdb.Require(t, err)
		before := s.call(t, a, "listChanges", id, "", 200).body
		s.logs.Reset()
		failed := s.call(t, a, q.op, q.path, q.body, 500)
		restDiagnostic(t, s, a, id, failed, object{"modules": []any{"changes", "storage"}, "steps": []any{"write book", "insert entity"}, "sqlstate": "23514", "db_message": "check violation"})
		wantFields(t, s.call(t, a, "listChanges", id, "", 200).body, before)
		rowsOf(t, s.call(t, a, "listRates", id, "", 200).body, "rates", 0)
		rowsOf(t, s.call(t, a, "getSettlement", id, "", 200).body, "transfers", 0)
	}
}
