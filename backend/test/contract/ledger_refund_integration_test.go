//go:build integration

package contract_test

import "testing"

func ledgerRefund(passport string, price int) object {
	return object{
		"status": "pending_customs", "passport_member_id": passport,
		"store": "雾川", "purchase_date": "2026-12-01", "tax_rate": "0.10",
		"tax_included": object{"amount": price, "currency": "JPY"},
	}
}

func wantRefundTotals(t *testing.T, overview object, pending, waiting, refunded int) {
	t.Helper()
	totals := obj(t, overview["totals"])
	wantMoney(t, totals, "pending_customs", "JPY", pending)
	wantMoney(t, totals, "customs_confirmed", "JPY", waiting)
	wantMoney(t, totals, "refunded", "JPY", refunded)
}

func wantRefundHints(t *testing.T, row object) {
	t.Helper()
	tr := obj(t, row["tax_refund"])
	wantFields(t, tr, object{"status": "pending_customs", "refunded": nil, "refund_method": nil})
	wantMoney(t, tr, "estimated_refund", "JPY", 200)
	hints := rowsOf(t, tr, "hints", 3)
	wantFields(t, hints[0], object{"kind": "below_threshold"})
	wantMoney(t, hints[0], "store_day_total", "JPY", 2000)
	wantMoney(t, hints[0], "shortfall", "JPY", 3000)
	wantFields(t, hints[1], object{"kind": "leave_by", "date": "2027-03-01"})
	wantFields(t, hints[2], object{"kind": "consumable"})
}

func TestLedgerRefundCannotExceedIncludedAmountOnCreateOrMerge(t *testing.T) {
	for _, tc := range []struct{ name, patch string }{
		{"create", ""},
		{"merge_refunded", `{"tax_refund":{"refunded":{"amount":201}}}`},
		{"merge_tax_included", `{"tax_refund":{"tax_included":{"amount":199}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, a, id, me := newItinerary(t)
			tr := ledgerRefund(me, 200)
			tr["status"], tr["refunded"] = "refunded", object{"amount": 200, "currency": "JPY"}
			// The purchase is larger than the tax-included portion. Only that portion caps the refund.
			in := object{"amount": object{"amount": 2200, "currency": "JPY"}, "tax_refund": tr}
			saved := s.call(t, a, "createExpense", id, ledgerInput(t, in), 201)
			path := id + "/" + textField(t, saved.body, "id")
			wantMoney(t, obj(t, saved.body["tax_refund"]), "refunded", "JPY", 200)
			before := s.call(t, a, "listChanges", id, "", 200).body
			if tc.patch == "" {
				tr["refunded"] = object{"amount": 201, "currency": "JPY"}
				wantRule(t, s.call(t, a, "createExpense", id, ledgerInput(t, in), 422), "tax_refund_exceeds_included")
			} else {
				wantRule(t, s.call(t, a, "patchExpense", path, tc.patch, 422, "If-Match", `"1"`), "tax_refund_exceeds_included")
			}
			wantFields(t, s.call(t, a, "listChanges", id, "", 200).body, before)
			wantFields(t, rowsOf(t, s.call(t, a, "listExpenses", id, "", 200).body, "items", 1)[0], saved.body)
			edited := s.call(t, a, "patchExpense", path, `{"tax_refund":{"refunded":{"amount":199}}}`, 200, "If-Match", `"1"`)
			wantMoney(t, obj(t, edited.body["tax_refund"]), "refunded", "JPY", 199)
			t.Log("refund equal to tax_included accepted, overage returned 422 tax_refund_exceeds_included without a write")
		})
	}
}

func TestLedgerLegacyExcessRefundNeedsCorrectionOnWebAndMCP(t *testing.T) {
	v := visit(t)
	tr := ledgerRefund(v.member, 200)
	tr["status"], tr["refunded"] = "refunded", object{"amount": 200, "currency": "JPY"}
	input := object{"amount": object{"amount": 2200, "currency": "JPY"}, "tax_refund": tr}
	const rule = "tax_refund_exceeds_included"
	for _, tc := range []struct {
		name, fix string
	}{
		{"correct", `{"description":"星原","tax_refund":{"refunded":{"amount":199}}}`},
		{"clear", `{"description":"星原","tax_refund":null}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			saved := v.call(t, v.owner, "createExpense", v.book, ledgerInput(t, input), 201)
			id := textField(t, saved.body, "id")
			path := v.book + "/" + id
			// Recreate a receipt stored before the cap was enforced.
			tag, err := v.pool.Exec(t.Context(), `UPDATE tp_expenses SET data=jsonb_set(data,'{tax_refund,refunded,amount}','201'::jsonb)
				WHERE book_id=$1 AND entity_key=$2`, v.book, id)
			if err != nil || tag.RowsAffected() != 1 {
				t.Fatal("could not prepare a legacy receipt")
			}
			read := v.call(t, v.peer, "getExpense", path, "", 200).body
			wantMoney(t, obj(t, read["tax_refund"]), "refunded", "JPY", 201)
			before := v.call(t, v.owner, "listChanges", v.book, "", 200).body
			wantRule(t, v.call(t, v.peer, "patchExpense", path, `{"description":"星原"}`, 422, "If-Match", `"1"`), rule)
			for _, invalid := range []string{`{"tax_refund":{"refunded":{"currency":"CNY"}}}`, `{"tax_refund":{"refunded":{"amount":"201"}}}`} {
				wantInvalid(t, v.call(t, v.owner, "patchExpense", path, invalid, 400, "If-Match", `"1"`), "tax_refund")
			}
			edit := object{"book_id": v.book, "expense_id": id, "version": 1, "description": "星原"}
			wantRule(t, reply{body: v.tool(t, "update_expense", edit, "rule_violation")}, rule)
			refund := object{"book_id": v.book, "expense_id": id, "version": 1, "tax_refund": object{"refunded": object{"amount": 202, "currency": "JPY"}}}
			wantRule(t, reply{body: v.tool(t, "set_tax_refund", refund, "rule_violation")}, rule)
			wantFields(t, v.call(t, v.owner, "listChanges", v.book, "", 200).body, before)
			wantFields(t, v.call(t, v.owner, "getExpense", path, "", 200).body, read)
			fixed := v.call(t, v.owner, "patchExpense", path, tc.fix, 200, "If-Match", `"1"`)
			wantFields(t, fixed.body, object{"version": 2, "description": "星原"})
			if tc.name == "clear" {
				wantFields(t, fixed.body, object{"tax_refund": nil})
			} else {
				wantMoney(t, obj(t, fixed.body["tax_refund"]), "refunded", "JPY", 199)
			}
		})
	}
}

func TestLedgerMissingRefundRateKeepsActualChargeAndRevaluesOnRateSet(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	tr := ledgerRefund(me, 2200)
	tr["status"], tr["refunded"] = "refunded", object{"amount": 200, "currency": "JPY"}
	in := object{"amount": tr["tax_included"], "charged": object{"amount": 9000, "currency": "CNY"}, "tax_refund": tr}
	first := s.call(t, a, "createExpense", id, ledgerInput(t, in), 201)
	charged := id + "/" + textField(t, first.body, "id")
	wantMoney(t, first.body, "effective", "CNY", 9000)
	wantFields(t, s.call(t, b, "listRates", id, "", 200).body, object{"missing": []any{"JPY"}})
	delete(in, "charged")
	second := s.call(t, a, "createExpense", id, ledgerInput(t, in), 201)
	uncharged := id + "/" + textField(t, second.body, "id")
	wantFields(t, second.body, object{"effective": nil})
	check := func(total int) {
		t.Helper()
		rows := rowsOf(t, s.call(t, b, "listBalances", id, "", 200).body, "balances", 2)
		wantLedgerBalance(t, rows[0], me, total, total/2, total/2, 0)
		wantLedgerBalance(t, rows[1], peer, 0, total/2, -total/2, 0)
		wantMoney(t, obj(t, s.call(t, b, "getBudget", id, "", 200).body["total"]), "actual", "CNY", total)
		wantRefundTotals(t, s.call(t, b, "listTaxRefunds", id, "", 200).body, 0, 0, 400)
	}
	check(9000)
	s.call(t, b, "setRate", id+"/JPY", ledgerRate, 201)
	wantFields(t, s.call(t, b, "listRates", id, "", 200).body, object{"missing": []any{}})
	wantMoney(t, s.call(t, b, "getExpense", charged, "", 200).body, "effective", "CNY", 8000)
	wantMoney(t, s.call(t, b, "getExpense", uncharged, "", 200).body, "effective", "CNY", 10000)
	check(18000)
	t.Log("missing JPY rate gave effective 9000 and null, rate 0.05 gave 8000 and 10000 CNY minor units, balances and budget recomputed")
}

func TestLedgerTaxRefundLifecycleRecomputesPayerAndShares(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	s.call(t, a, "setRate", id+"/JPY", ledgerRate, 201)
	in := object{"category": "food", "amount": object{"amount": 2200, "currency": "JPY"}, "tax_refund": ledgerRefund(peer, 2200)}
	saved := s.call(t, a, "createExpense", id, ledgerInput(t, in), 201)
	path := id + "/" + textField(t, saved.body, "id")
	wantRefundHints(t, saved.body)
	check := func(expense object, pending, waiting, refunded, paid, outstanding int) {
		t.Helper()
		overview := s.call(t, b, "listTaxRefunds", id, "", 200).body
		wantFields(t, overview, object{"departure_date": "2026-12-05", "rules": "jp"})
		wantRefundTotals(t, overview, pending, waiting, refunded)
		group := rowsOf(t, overview, "groups", 1)[0]
		wantFields(t, group, object{"passport_member_id": peer, "expenses": []any{expense}})
		wantMoney(t, group, "estimated", "JPY", 200)
		wantMoney(t, group, "refunded", "JPY", refunded)
		wantMoney(t, expense, "effective", "CNY", paid)
		balances := s.call(t, b, "listBalances", id, "", 200).body
		wantMoney(t, balances, "pending_refunds", "CNY", outstanding)
		rows := rowsOf(t, balances, "balances", 2)
		wantLedgerBalance(t, rows[0], me, paid, (paid+1)/2, paid/2, outstanding)
		wantLedgerBalance(t, rows[1], peer, 0, paid/2, -paid/2, 0)
	}
	// The unchanged status counter includes this purchase, but the
	// estimate stays outside in-transit amounts until customs confirms it.
	check(saved.body, 200, 0, 0, 11000, 0)
	refunds := obj(t, s.call(t, a, "listBalances", id, "", 200).body["refund_summary"])
	wantMoney(t, obj(t, refunds["shared"]), "below_threshold", "CNY", 1000)
	const confirmed = `{"tax_refund":{"status":"customs_confirmed"}}`
	waiting := s.call(t, b, "patchExpense", path, confirmed, 200, "If-Match", `"1"`)
	wantFields(t, obj(t, waiting.body["tax_refund"]), object{"status": "customs_confirmed", "store": "雾川", "hints": []any{}})
	check(waiting.body, 0, 200, 0, 11000, 1000)
	missing := s.call(t, b, "patchExpense", path, `{"tax_refund":{"status":"refunded"}}`, 422, "If-Match", `"2"`)
	wantRule(t, missing, "refunded_amount_required")
	const paid = `{"tax_refund":{"status":"refunded","refunded":{"amount":181,"currency":"JPY"}}}`
	received := s.call(t, b, "patchExpense", path, paid, 200, "If-Match", `"2"`)
	wantFields(t, received.body, object{"version": 3, "updated_by_member_id": peer})
	check(received.body, 0, 0, 181, 10095, 0)
	back := s.call(t, a, "patchExpense", path, `{"tax_refund":{"status":"customs_confirmed","refunded":null}}`, 422, "If-Match", `"3"`)
	wantRule(t, back, "invalid_refund_transition")
	cleared := s.call(t, a, "patchExpense", path, `{"tax_refund":null}`, 200, "If-Match", `"3"`)
	wantFields(t, cleared.body, object{"version": 4, "tax_refund": nil})
	wantMoney(t, cleared.body, "effective", "CNY", 11000)
	empty := s.call(t, b, "listTaxRefunds", id, "", 200).body
	wantRefundTotals(t, empty, 0, 0, 0)
	rowsOf(t, empty, "groups", 0)
}

func TestLedgerRefundGroupsSeparatePassportsAndExcludeFailedFromTotals(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	// Both purchases use the same store and date, but different passports.
	first := object{"amount": object{"amount": 2200, "currency": "JPY"}, "tax_refund": ledgerRefund(me, 2200), "category": "food"}
	one := s.call(t, a, "createExpense", id, ledgerInput(t, first), 201)
	tr := ledgerRefund(peer, 3240)
	tr["tax_rate"] = "0.08"
	second := object{"amount": object{"amount": 3240, "currency": "JPY"}, "tax_refund": tr}
	two := s.call(t, b, "createExpense", id, ledgerInput(t, second), 201)
	wantRefundHints(t, s.call(t, b, "getExpense", id+"/"+textField(t, one.body, "id"), "", 200).body)
	before := s.call(t, a, "listTaxRefunds", id, "", 200).body
	wantRefundTotals(t, before, 440, 0, 0)
	groups := rowsOf(t, before, "groups", 2)
	wantFields(t, groups[0], object{"passport_member_id": me, "expenses": []any{one.body}})
	wantFields(t, groups[1], object{"passport_member_id": peer, "expenses": []any{two.body}})
	wantMoney(t, groups[1], "estimated", "JPY", 240)
	path := id + "/" + textField(t, two.body, "id")
	s.call(t, b, "patchExpense", path, `{"tax_refund":{"status":"customs_confirmed"}}`, 200, "If-Match", `"1"`)
	wantRefundTotals(t, s.call(t, b, "listTaxRefunds", id, "", 200).body, 200, 240, 0)
	failed := s.call(t, b, "patchExpense", path, `{"tax_refund":{"status":"failed"}}`, 200, "If-Match", `"2"`)
	wantFields(t, obj(t, failed.body["tax_refund"]), object{"status": "failed", "refunded": nil, "hints": []any{}})
	after := s.call(t, a, "listTaxRefunds", id, "", 200).body
	wantRefundTotals(t, after, 200, 0, 0)
	group := rowsOf(t, after, "groups", 2)[1]
	wantFields(t, group, object{"passport_member_id": peer, "expenses": []any{failed.body}})
	wantMoney(t, group, "estimated", "JPY", 0)
	wantRule(t, s.call(t, b, "patchExpense", path, `{"tax_refund":{"status":"pending_customs"}}`, 422, "If-Match", `"3"`), "invalid_refund_transition")
}
