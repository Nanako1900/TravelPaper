//go:build integration

package contract_test

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestLedgerMissingRateThenLiveRevaluationAndChargePriority(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	const jpy = `{"date":"2026-12-01","amount":{"currency":"JPY","amount":101}}`
	const charged = `{"date":"2026-12-02","amount":{"currency":"JPY","amount":500},"charged":{"currency":"CNY","amount":200}}`
	first := s.call(t, a, "createExpense", id, jpy, 201)
	wantFields(t, first.body, object{"effective": nil})
	table := s.call(t, b, "listRates", id, "", 200).body
	wantFields(t, table, object{"settle_currency": "CNY", "rates": []any{}, "missing": []any{"JPY"}})
	unknown := s.call(t, b, "listBalances", id, "", 200).body
	wantFields(t, unknown, object{"settled": false})
	wantFields(t, s.call(t, b, "getSettlement", id, "", 200).body, object{"settled": false, "transfers": []any{}})
	empty := rowsOf(t, unknown, "balances", 2)
	wantLedgerBalance(t, empty[0], me, 0, 0, 0, 0)
	wantLedgerBalance(t, empty[1], peer, 0, 0, 0, 0)
	second := s.call(t, b, "createExpense", id, charged, 201)
	check := func(effective, net int) {
		t.Helper()
		rows := rowsOf(t, s.call(t, b, "listExpenses", id, "", 200).body, "items", 2)
		wantFields(t, rows[0], second.body)
		wantMoney(t, rows[0], "effective", "CNY", 200)
		wantFields(t, rows[1], object{"id": first.body["id"], "version": 1})
		wantMoney(t, rows[1], "effective", "CNY", effective)
		report := s.call(t, a, "listBalances", id, "", 200).body
		wantMoney(t, report, "my_net", "CNY", net)
		balances := rowsOf(t, report, "balances", 2)
		wantLedgerBalance(t, balances[0], me, effective, (effective+1)/2+100, net, 0)
		wantLedgerBalance(t, balances[1], peer, 200, effective/2+100, -net, 0)
		wantMoney(t, obj(t, s.call(t, b, "getBudget", id, "", 200).body["total"]), "actual", "CNY", effective+200)
	}
	path := id + "/JPY"
	rate := s.call(t, a, "setRate", path, ledgerRate, 201)
	wantFields(t, rate.body, object{"currency": "JPY", "version": 1, "rate": "0.05", "updated_by_member_id": me})
	wantFields(t, s.call(t, b, "listRates", id, "", 200).body, object{"rates": []any{rate.body}, "missing": []any{}})
	check(505, 152)
	updated := s.call(t, b, "setRate", path, `{"rate":"0.045"}`, 200, "If-Match", `"1"`)
	wantFields(t, updated.body, object{"currency": "JPY", "version": 2, "rate": "0.045", "updated_by_member_id": peer})
	check(455, 127)
	undo := s.call(t, a, "revertChangeSet", id+"/"+updated.header.Get("X-Change-Set"), "", 200)
	wantFields(t, rowsOf(t, undo.body, "results", 1)[0], object{"outcome": "reverted", "reason": nil})
	check(505, 152)
}

type ledgerRateEdit struct {
	who          browser
	member, rate string
	w            *httptest.ResponseRecorder
}

func raceLedgerRates(t *testing.T, s *site, a browser, id, me string, creating bool) (reply, ledgerRateEdit, ledgerRateEdit) {
	t.Helper()
	b, peer := itineraryPeer(t, s, a, id)
	path := id + "/JPY"
	status, version := 201, 1
	rates := []any{}
	var headers []string
	if !creating {
		status, version = 200, 2
		rates = append(rates, s.call(t, a, "setRate", path, ledgerRate, 201).body)
		headers = []string{"If-Match", `"1"`}
	}
	edits := []ledgerRateEdit{{a, me, "0.06", httptest.NewRecorder()}, {b, peer, "0.04", httptest.NewRecorder()}}
	requests := make([]*http.Request, len(edits))
	for i, e := range edits {
		wantFields(t, s.call(t, e.who, "listRates", id, "", 200).body, object{"rates": rates})
		requests[i] = s.request(t, e.who, "setRate", path, ledgerInput(t, object{"rate": e.rate}), headers...)
	}
	var ready, done sync.WaitGroup
	ready.Add(len(edits))
	start := make(chan struct{})
	for i, e := range edits {
		done.Go(func() {
			ready.Done()
			<-start
			s.handler.ServeHTTP(e.w, requests[i])
		})
	}
	ready.Wait()
	close(start)
	done.Wait()
	win, lose := edits[0], edits[1]
	if lose.w.Code == status {
		win, lose = lose, win
	}
	saved := s.check(t, "setRate", win.w, status)
	wantFields(t, saved.body, object{"version": version, "rate": win.rate, "currency": "JPY", "updated_by_member_id": win.member})
	wantProblem(t, s.check(t, "setRate", lose.w, 409), "version_conflict", object{"current": saved.body})
	wantFields(t, s.call(t, lose.who, "listRates", id, "", 200).body, object{"rates": []any{saved.body}})
	t.Logf("two concurrent JPY writes returned %d + %d version_conflict, current matches the winning rate %s and version %d", win.w.Code, lose.w.Code, win.rate, version)
	return saved, win, lose
}

func TestLedgerConcurrentFirstRateReturnsTheWinningVersion(t *testing.T) {
	s, a, id, me := newItinerary(t)
	saved, _, lose := raceLedgerRates(t, s, a, id, me, true)
	group := itineraryChange(t, s, lose.who, id, saved)
	wantFields(t, rowsOf(t, group, "ops", 1)[0], object{"entity": "rate", "action": "create"})
	retry := s.call(t, lose.who, "setRate", id+"/JPY", ledgerInput(t, object{"rate": lose.rate}), 200, "If-Match", `"1"`)
	wantFields(t, retry.body, object{"version": 2, "rate": lose.rate, "currency": "JPY", "updated_by_member_id": lose.member})
}

func TestLedgerConcurrentRateEditsReturnTheWinningVersion(t *testing.T) {
	s, a, id, me := newItinerary(t)
	saved, win, _ := raceLedgerRates(t, s, a, id, me, false)
	latest := rowsOf(t, s.call(t, a, "listChanges", id+"?limit=1", "", 200).body, "items", 1)[0]
	wantFields(t, latest, object{"id": saved.header.Get("X-Change-Set"), "op_count": 1})
	op := rowsOf(t, latest, "ops", 1)[0]
	wantFields(t, op, object{"entity": "rate", "action": "update"})
	wantFields(t, rowsOf(t, op, "fields", 1)[0], object{"name": "rate", "before": "0.05", "after": win.rate})
}

func TestLedgerRateInputAndRecreationAfterUndo(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	path := id + "/JPY"
	wantProblem(t, s.call(t, a, "setRate", path, ledgerRate, 404, "If-Match", `"1"`), "not_found", nil)
	wantInvalid(t, s.call(t, a, "setRate", id+"/CNY", ledgerRate, 400), "currency")
	for _, rate := range []any{"0", "0.00", "-1", "1e3", "0.0000000000001", 1} {
		wantInvalid(t, s.call(t, a, "setRate", path, ledgerInput(t, object{"rate": rate}), 400), "rate")
	}
	created := s.call(t, a, "setRate", path, ledgerRate, 201)
	undo := s.call(t, a, "revertChangeSet", id+"/"+created.header.Get("X-Change-Set"), "", 200)
	wantFields(t, rowsOf(t, undo.body, "results", 1)[0], object{"outcome": "reverted", "reason": nil})
	rowsOf(t, s.call(t, a, "listRates", id, "", 200).body, "rates", 0)
	next := s.call(t, a, "setRate", path, `{"rate":"0.04"}`, 201)
	wantFields(t, next.body, object{"version": 3, "rate": "0.04", "currency": "JPY"})
	wantProblem(t, s.call(t, a, "setRate", path, ledgerRate, 409, "If-Match", `"1"`), "version_conflict", object{"current": next.body})
}

func TestLedgerUnrepresentableTotalsAreRejected(t *testing.T) {
	s, a, id, me := newItinerary(t)
	in := object{"amount": object{"amount": 9007199254740991, "currency": "CNY"}}
	s.call(t, a, "createExpense", id, ledgerInput(t, in), 201)
	s.call(t, a, "createExpense", id, ledgerExpense, 201)
	for _, op := range []string{"listBalances", "getSettlement", "getBudget"} {
		wantRule(t, s.call(t, a, op, id, "", 422), "amount_out_of_range")
	}
	tr := ledgerRefund(me, 9007199254740991)
	tr["estimated_refund"] = tr["tax_included"]
	in = object{"amount": tr["tax_included"], "tax_refund": tr}
	s.call(t, a, "createExpense", id, ledgerInput(t, in), 201)
	wantRule(t, s.call(t, a, "setRate", id+"/JPY", ledgerRate, 422), "amount_out_of_range")
	wantFields(t, s.call(t, a, "listRates", id, "", 200).body, object{"rates": []any{}, "missing": []any{"JPY"}})
	s.call(t, a, "createExpense", id, ledgerInput(t, in), 201)
	wantRule(t, s.call(t, a, "listTaxRefunds", id, "", 422), "amount_out_of_range")
}
