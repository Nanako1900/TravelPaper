//go:build integration

package contract_test

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func wantEqualExpense(t *testing.T, expense object, first, second, payer string, amount int) {
	t.Helper()
	wantFields(t, obj(t, expense["split"]), object{
		"mode": "equal", "parts": []any{object{"member_id": first}, object{"member_id": second}},
	})
	wantFields(t, rowsOf(t, expense, "payers", 1)[0], object{"member_id": payer, "amount": amount})
}

func TestLedgerExpenseDefaultsMergePatchAndConflict(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	created := s.call(t, b, "createExpense", id, ledgerExpense, 201, "Idempotency-Key", "expense")
	wantReplay(t, created, s.call(t, b, "createExpense", id, ledgerExpense, 201, "Idempotency-Key", "expense"))
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	at, err := time.Parse(time.RFC3339, textField(t, created.body, "created_at"))
	if err != nil {
		t.Fatal(err)
	}
	wantFields(t, created.body, object{
		"book_id": id, "version": 1, "updated_by_member_id": peer, "date": at.In(tokyo).Format(time.DateOnly),
		"description": nil, "category": "other", "charged": nil, "item_id": nil, "booking_id": nil, "tax_refund": nil, "attachment_ids": []any{},
	})
	wantEqualExpense(t, created.body, me, peer, peer, 200)
	wantMoney(t, created.body, "amount", "CNY", 200)
	wantMoney(t, created.body, "effective", "CNY", 200)
	path := id + "/" + textField(t, created.body, "id")
	s.call(t, a, "createMember", id, `{"name":"团团"}`, 201)
	wantFields(t, s.call(t, a, "getExpense", path, "", 200).body, created.body)
	const change = `{"amount":{"amount":201},"description":"雾川","date":"2026-11-30"}`
	req := s.request(t, a, "patchExpense", path, change, "If-Match", `"1"`)
	req.Header.Set("Content-Type", "application/merge-patch+json")
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, req)
	saved := s.check(t, "patchExpense", w, 200)
	wantFields(t, saved.body, object{"version": 2, "date": "2026-11-30", "description": "雾川", "updated_by_member_id": me})
	wantEqualExpense(t, saved.body, me, peer, peer, 201)
	wantMoney(t, saved.body, "amount", "CNY", 201)
	wantMoney(t, saved.body, "effective", "CNY", 201)
	wantProblem(t, s.call(t, b, "patchExpense", path, `{"description":null}`, 409, "If-Match", `"1"`), "version_conflict", object{"current": saved.body})
	wantProblem(t, s.call(t, b, "deleteExpense", path, "", 409, "If-Match", `"1"`), "version_conflict", object{"current": saved.body})
	revised := s.call(t, b, "patchExpense", path, `{"description":null}`, 200, "If-Match", `"2"`)
	wantFields(t, revised.body, object{"version": 3, "description": nil, "amount": saved.body["amount"], "updated_by_member_id": peer})
	rowsOf(t, s.call(t, a, "listExpenses", id, "", 200).body, "items", 1)
}

func TestLedgerTwoPayersAndSplitModesAfterActualCharge(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	in := object{
		"amount": object{"amount": 400, "currency": "JPY"}, "charged": object{"amount": 1001, "currency": "CNY"},
		"payers": []object{{"member_id": peer, "amount": 300}, {"member_id": me, "amount": 100}},
	}
	saved := s.call(t, a, "createExpense", id, ledgerInput(t, in), 201)
	path := id + "/" + textField(t, saved.body, "id")
	wantFields(t, s.call(t, a, "listRates", id, "", 200).body, object{"missing": []any{}})
	// Reverse input order. Any remaining unit still goes to the earlier member.
	version := 1
	for i, tc := range []struct {
		mode          string
		parts         []object
		first, second int
	}{
		{"equal", nil, 501, 500},
		{"subset", []object{{"member_id": peer}}, 0, 1001},
		{"shares", []object{{"member_id": peer, "shares": 1}, {"member_id": me, "shares": 2}}, 668, 333},
		{"exact", []object{{"member_id": peer, "amount": 160}, {"member_id": me, "amount": 240}}, 601, 400},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			current := saved.body
			if i > 0 {
				patch := ledgerInput(t, object{"split": object{"mode": tc.mode, "parts": tc.parts}})
				current = s.call(t, b, "patchExpense", path, patch, 200, "If-Match", fmt.Sprintf(`"%d"`, version)).body
				version++
			}
			wantFields(t, obj(t, current["split"]), object{"mode": tc.mode})
			wantMoney(t, current, "effective", "CNY", 1001)
			result := s.call(t, a, "listBalances", id, "", 200).body
			wantFields(t, result, object{"suggested_payer_member_id": me, "settled": false})
			rows := rowsOf(t, result, "balances", 2)
			wantLedgerBalance(t, rows[0], me, 251, tc.first, 251-tc.first, 0)
			wantLedgerBalance(t, rows[1], peer, 750, tc.second, 750-tc.second, 0)
		})
	}
}

func TestLedgerExpenseValidationKeepsSavedVersion(t *testing.T) {
	s, a, id, me := newItinerary(t)
	_, peer := itineraryPeer(t, s, a, id)
	saved := s.call(t, a, "createExpense", id, ledgerExpense, 201)
	path := id + "/" + textField(t, saved.body, "id")
	for _, tc := range []struct{ field, patch string }{
		{"date", `{"date":"2026-02-29"}`}, {"description", ledgerInput(t, object{"description": strings.Repeat("雾", 201)})},
		{"category", `{"category":"shopping"}`}, {"body", `{"effective":null}`},
		{"amount", `{"amount":{"amount":201.5}}`}, {"amount", `{"amount":{"amount":0}}`},
		{"charged", `{"charged":{"currency":"CNY","amount":150}}`},
		{"split", fmt.Sprintf(`{"split":{"mode":"shares","parts":[{"member_id":%q,"shares":0}]}}`, me)},
		{"payers", fmt.Sprintf(`{"payers":[{"member_id":%q,"amount":120},{"member_id":%q,"amount":80}]}`, me, me)},
	} {
		wantInvalid(t, s.call(t, a, "patchExpense", path, tc.patch, 400, "If-Match", `"1"`), tc.field)
	}
	allocation := []object{{"member_id": me, "amount": 120}, {"member_id": peer, "amount": 81}}
	for rule, change := range map[string]object{
		"payers_total":        {"payers": allocation},
		"split_total":         {"split": object{"mode": "exact", "parts": allocation}},
		"amount_out_of_range": {"amount": object{"currency": "CNY", "amount": 9007199254740992}},
	} {
		wantRule(t, s.call(t, a, "patchExpense", path, ledgerInput(t, change), 422, "If-Match", `"1"`), rule)
		if rule != "amount_out_of_range" {
			change["amount"] = object{"amount": 200, "currency": "CNY"}
		}
		wantRule(t, s.call(t, a, "createExpense", id, ledgerInput(t, change), 422), rule)
	}
	wantFields(t, rowsOf(t, s.call(t, a, "listExpenses", id, "", 200).body, "items", 1)[0], saved.body)
}

func TestLedgerExpensePagesAndFilterIntersections(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	item := textField(t, s.call(t, a, "createItem", id, itineraryItem, 201).body, "id")
	in := object{
		"date": "2026-12-03", "category": "food", "amount": object{"amount": 2200, "currency": "JPY"},
		"split": object{"mode": "subset", "parts": []object{{"member_id": peer}}},
	}
	first := s.call(t, b, "createExpense", id, ledgerInput(t, in), 201)
	in["category"], in["item_id"], in["tax_refund"] = "shop", item, ledgerRefund(me, 2200)
	second := s.call(t, a, "createExpense", id, ledgerInput(t, in), 201)
	in["date"], in["category"], in["item_id"] = "2026-12-01", "food", nil
	in["split"] = object{"mode": "subset", "parts": []object{{"member_id": me}}}
	obj(t, in["tax_refund"])["status"] = "failed"
	third := s.call(t, b, "createExpense", id, ledgerInput(t, in), 201)
	list := func(query string, next any, expected ...object) {
		t.Helper()
		page := s.call(t, a, "listExpenses", id+"?"+query, "", 200).body
		wantFields(t, page, object{"next_cursor": next})
		for i, row := range rowsOf(t, page, "items", len(expected)) {
			wantFields(t, row, expected[i])
		}
	}
	list("limit=2", first.body["id"], second.body, first.body)
	list("limit=2&cursor="+textField(t, first.body, "id"), nil, third.body)
	list("date=2026-12-03", nil, second.body, first.body)
	list("category=food", nil, first.body, third.body)
	list("item_id="+item, nil, second.body)
	list("member_id="+me, nil, second.body, third.body) // payer only, then participant only
	list("tax_refund=any", nil, second.body, third.body)
	list("tax_refund=failed", nil, third.body)
	list("member_id="+me+"&category=food", nil, third.body)
	list("category=food&item_id="+item, nil)
	list("tax_refund=any&limit=1", second.body["id"], second.body)
	list("tax_refund=any&limit=1&cursor="+textField(t, second.body, "id"), nil, third.body)
	wantExpenseQueryError(t, s, a, id+"?category=food&cursor="+textField(t, second.body, "id"), "cursor")
	overview := s.call(t, a, "listTaxRefunds", id, "", 200).body
	wantRefundTotals(t, overview, 200, 0, 0)
	wantMoney(t, rowsOf(t, overview, "groups", 1)[0], "estimated", "JPY", 200)
}

func TestLedgerDefaultExpensePageAndInvalidQueries(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	var created []object
	for day := 1; day <= 21; day++ {
		input := fmt.Sprintf(`{"amount":{"amount":200,"currency":"CNY"},"date":"2026-12-%02d"}`, day)
		created = append(created, s.call(t, a, "createExpense", id, input, 201).body)
	}
	page := s.call(t, a, "listExpenses", id, "", 200).body
	for i, row := range rowsOf(t, page, "items", 20) {
		wantFields(t, row, created[20-i])
	}
	wantFields(t, page, object{"next_cursor": created[1]["id"]})
	last := s.call(t, a, "listExpenses", id+"?cursor="+textField(t, page, "next_cursor"), "", 200)
	wantFields(t, last.body, object{"items": []any{created[0]}, "next_cursor": nil})
	for query, field := range map[string]string{
		"date=2026-02-29": "date", "category=shopping": "category", "item_id=unknown": "item_id",
		"member_id=unknown": "member_id", "tax_refund=none": "tax_refund", "category=food&category=shop": "query",
		"limit=101": "limit", "limit=0": "limit", "cursor=": "cursor",
	} {
		wantExpenseQueryError(t, s, a, id+"?"+query, field)
	}
}

func TestLedgerUndoEditAndDeleteKeepsLatestRecoveryIdentity(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	expense := s.call(t, a, "createExpense", id, ledgerExpense, 201)
	path := id + "/" + textField(t, expense.body, "id")
	trash := func() string {
		t.Helper()
		row := rowsOf(t, s.call(t, a, "listTrash", id, "", 200).body, "items", 1)[0]
		return id + "/" + textField(t, row, "id")
	}
	s.call(t, a, "deleteExpense", path, "", 204, "If-Match", `"1"`)
	old := trash()
	s.call(t, a, "restoreTrashEntry", old, "", 200)
	patched := s.call(t, a, "patchExpense", path, `{"amount":{"amount":300}}`, 200, "If-Match", `"3"`)
	group := patched.header.Get("X-Change-Set")
	s.call(t, a, "deleteExpense", path, "", 204, "If-Match", `"4"`, "X-Change-Set", group)
	last := trash()
	if last == old {
		t.Fatal("expected a fresh trash entry")
	}
	undo := s.call(t, a, "revertChangeSet", id+"/"+group, "", 200)
	for _, op := range rowsOf(t, undo.body, "results", 2) {
		wantFields(t, op, object{"outcome": "reverted", "reason": nil})
	}
	got := s.call(t, a, "getExpense", path, "", 200).body
	wantFields(t, got, object{"version": 7, "amount": expense.body["amount"], "payers": expense.body["payers"]})
	wantRule(t, s.call(t, a, "restoreTrashEntry", last, "", 422), "already_exists")
	wantProblem(t, s.call(t, a, "restoreTrashEntry", old, "", 404), "not_found", nil)
}

func TestLedgerExpenseAttentionUsesLatestEditAndBothSetsOfPeople(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	// The peer already participates in this new expense. Only a subsequent
	// change by another person should raise expense_changed.
	s.call(t, a, "createExpense", id, ledgerExpense, 201)
	wantAttention(t, s, b)
	parts := func(member string) object {
		return object{"mode": "subset", "parts": []object{{"member_id": member}}}
	}
	payer := func(member string) []object {
		return []object{{"member_id": member, "amount": 200}}
	}
	in := object{"amount": object{"amount": 200, "currency": "CNY"}, "date": "2026-12-02", "split": parts(me)}
	created := s.call(t, a, "createExpense", id, ledgerInput(t, in), 201)
	path := id + "/" + textField(t, created.body, "id")
	wantAttention(t, s, b)
	wantAttention(t, s, a)
	reminder := object{
		"kind": "expense_changed", "date": "2026-12-02", "subject": "星原", "actor_member_id": me,
		"target": object{"book_id": id, "type": "expense", "id": created.body["id"]},
	}
	for i, tc := range []struct {
		patch    object
		affected bool
	}{
		{object{"description": "星原"}, false},
		{object{"payers": payer(peer)}, true},
		{object{"payers": payer(me)}, true},
		{object{"category": "stay"}, false},
		{object{"split": parts(peer)}, true},
		{object{"split": parts(me)}, true},
	} {
		s.call(t, a, "patchExpense", path, ledgerInput(t, tc.patch), 200, "If-Match", fmt.Sprintf(`"%d"`, i+1))
		wantAttention(t, s, a)
		if tc.affected {
			wantAttention(t, s, b, reminder)
		} else {
			wantAttention(t, s, b)
		}
	}
	s.call(t, b, "patchExpense", path, `{"description":"雾川"}`, 200, "If-Match", `"7"`)
	reminder["actor_member_id"], reminder["subject"] = peer, "雾川"
	wantAttention(t, s, a, reminder)
	wantAttention(t, s, b)
	s.call(t, b, "deleteExpense", path, "", 204, "If-Match", `"8"`)
	wantAttention(t, s, a)
}
