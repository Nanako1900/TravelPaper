//go:build integration

package contract_test

import (
	"crypto/rand"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/sample"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

// Use the sampleLedger.ts purchases with B11 refund eligibility. Exercise
// the actual seed commands and the responses seen by two separate accounts.
func TestSeededLedgerMatchesReferenceAmountsSharesRefundsAndTransfers(t *testing.T) {
	s := devSite(t)
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	made, err := sample.Seed(t.Context(), s.engine, session.New(s.pool, rand.Text()+rand.Text()), start)
	testdb.Require(t, err)
	if !made {
		t.Fatal("missing example")
	}
	a, b := s.login(t, "阿树"), s.login(t, "小禾")
	id := textField(t, rowsOf(t, s.call(t, a, "listBooks", "", "", 200).body, "items", 1)[0], "id")
	members := rowsOf(t, s.call(t, a, "getBook", id, "", 200).body, "members", 3)
	me, peer, guest := textField(t, members[0], "id"), textField(t, members[1], "id"), textField(t, members[2], "id")
	table := s.call(t, b, "listRates", id, "", 200).body
	wantFields(t, table, object{"settle_currency": "CNY", "missing": []any{"USD"}})
	wantFields(t, rowsOf(t, table, "rates", 1)[0], object{"rate": "0.0485", "currency": "JPY", "version": 1, "updated_by_member_id": peer})
	report := s.call(t, a, "listBalances", id, "", 200).body
	wantFields(t, report, object{"suggested_payer_member_id": guest, "settled": false})
	wantMoney(t, report, "my_spent", "CNY", 303644)
	wantMoney(t, report, "my_net", "CNY", -114202)
	wantMoney(t, report, "pending_refunds", "CNY", 16975)
	refunds := obj(t, report["refund_summary"])
	wantMoney(t, obj(t, refunds["shared"]), "below_threshold", "CNY", 2037)
	wantMoney(t, obj(t, refunds["shared"]), "in_transit", "CNY", 7275)
	wantMoney(t, obj(t, refunds["mine"]), "in_transit", "CNY", 9700)
	balances := rowsOf(t, report, "balances", 3)
	wantLedgerBalance(t, balances[0], me, 82742, 196944, -114202, 0)
	wantLedgerBalance(t, balances[1], peer, 325192, 130934, 194258, 7275)
	wantLedgerBalance(t, balances[2], guest, 61110, 141166, -80056, 0)
	other := s.call(t, b, "listBalances", id, "", 200).body
	wantFields(t, other, object{"balances": report["balances"]})
	wantMoney(t, other, "my_spent", "CNY", 130934)
	wantMoney(t, other, "pending_refunds", "CNY", 7275)
	transfers := rowsOf(t, s.call(t, a, "getSettlement", id, "", 200).body, "transfers", 2)
	for i, from := range []string{me, guest} {
		wantFields(t, transfers[i], object{"from_member_id": from, "to_member_id": peer, "id": nil, "status": "suggested"})
		wantMoney(t, transfers[i], "amount", "CNY", []int{114202, 80056}[i])
	}
	var cancelled int
	testdb.Require(t, s.pool.QueryRow(t.Context(), `SELECT count(*) FROM tp_transfers
 WHERE book_id=$1 AND deleted_at IS NOT NULL AND version=2 AND data->>'status'='sent'
 AND data->>'from_member_id'=$2 AND data->>'to_member_id'=$3 AND data#>>'{amount,amount}'='114202'`, id, me, peer).Scan(&cancelled))
	if cancelled != 1 {
		t.Fatal("missing cancelled transfer")
	}
	wantRefundTotals(t, s.call(t, a, "listTaxRefunds", id, "", 200).body, 2420, 1500, 950)
	wantRefundTotals(t, s.call(t, b, "listTaxRefunds", id, "", 200).body, 420, 1500, 950)
	budget := s.call(t, b, "getBudget", id, "", 200).body
	total := obj(t, budget["total"])
	wantMoney(t, total, "actual", "CNY", 469044)
	wantFields(t, obj(t, total["estimate"]), object{"currency": "CNY", "min": 212430, "max": 241530})
	for _, row := range rowsOf(t, budget, "by_member", 3) {
		wantFields(t, obj(t, row["estimate"]), object{"currency": "CNY", "min": 70810, "max": 80510})
	}
	rowsOf(t, s.call(t, b, "listExpenses", id, "", 200).body, "items", 10)
	checkSamplePurchases(t, s, a, id, peer, start)
}

func checkSamplePurchases(t *testing.T, s *site, a browser, id, peer string, start time.Time) {
	t.Helper()
	list := rowsOf(t, s.call(t, a, "listExpenses", id, "", 200).body, "items", 11)
	byID := map[string]object{}
	for _, row := range list {
		byID[textField(t, row, "id")] = row
	}
	wantMoney(t, list[0], "amount", "USD", 2500)
	wantFields(t, list[0], object{"effective": nil, "date": start.AddDate(0, 0, 4).Format(time.DateOnly)})
	for i, w := range []struct {
		day, n, cost int
		mode         string
	}{
		{3, 16500, 80025, "shares"}, {2, 11000, 48742, "equal"}, {2, 22000, 106700, "personal"},
		{1, 4620, 22407, "subset"}, {1, 6000, 29100, "exact"}, {1, 3300, 16005, "equal"},
		{0, 12600, 61110, "subset"}, {-5, 3000, 15230, "equal"}, {-12, 4500, 21825, "equal"}, {-20, 36000, 174600, "equal"},
	} {
		row := list[i+1]
		wantMoney(t, row, "amount", "JPY", w.n)
		wantMoney(t, row, "effective", "CNY", w.cost)
		wantFields(t, row, object{"date": start.AddDate(0, 0, w.day).Format(time.DateOnly)})
		wantFields(t, obj(t, row["split"]), object{"mode": w.mode})
	}
	wantMoney(t, list[8], "charged", "CNY", 15230)
	hint := rowsOf(t, obj(t, list[4]["tax_refund"]), "hints", 2)[0]
	wantFields(t, hint, object{"kind": "below_threshold"})
	wantMoney(t, hint, "store_day_total", "JPY", 4200)
	wantMoney(t, hint, "shortfall", "JPY", 800)
	linked := 0
	for _, b := range rowsOf(t, s.call(t, a, "listBookings", id, "", 200).body, "items", 5) {
		if b["status"] != "booked" {
			continue
		}
		expense := byID[textField(t, b, "expense_id")]
		wantFields(t, b, object{"assignee_member_id": peer})
		wantFields(t, expense, object{"booking_id": b["id"], "amount": b["paid"], "item_id": b["item_id"]})
		linked++
	}
	if linked != 2 {
		t.Fatal("expected two paid bookings")
	}
}
