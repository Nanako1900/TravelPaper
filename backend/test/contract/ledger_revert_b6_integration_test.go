//go:build integration

package contract_test

import "testing"

func revertSentTransfer(t *testing.T, s *site, who browser, book, actor string, marked reply) {
	t.Helper()
	wantFields(t, marked.body, object{"status": "sent", "version": 1})
	key := textField(t, marked.body, "id")
	source := marked.header.Get("X-Change-Set")
	undo := s.call(t, who, "revertChangeSet", book+"/"+source, "", 200)
	result := rowsOf(t, undo.body, "results", 1)[0]
	if result["outcome"] == "skipped" && result["reason"] == "changed_since" {
		t.Fatal("revert of an unchanged sent transfer returned skipped/changed_since")
	}
	wantFields(t, result, object{"outcome": "reverted", "reason": nil})
	if inverse := undo.header.Get("X-Change-Set"); inverse == "" || inverse == source {
		t.Fatal("expected a new change set for the inverse transfer operation")
	}
	original := itineraryChange(t, s, who, book, marked)
	wantFields(t, original, object{"status": "reverted", "op_count": 1})
	wantFields(t, rowsOf(t, original, "ops", 1)[0], object{
		"id": result["op_id"], "entity": "transfer", "entity_id": key, "action": "create", "reverted": true,
	})
	group := itineraryChange(t, s, who, book, undo)
	wantFields(t, undo.body, object{"change_set": group})
	wantFields(t, group, object{"status": "applied", "op_count": 1})
	wantFields(t, obj(t, group["actor"]), object{"via": "web", "member_id": actor})
	wantFields(t, rowsOf(t, group, "ops", 1)[0], object{
		"entity": "transfer", "entity_id": key, "action": "delete", "reverted": false,
	})
	wantProblem(t, s.call(t, who, "cancelTransfer", book+"/"+key, "", 404, "If-Match", `"1"`), "not_found", nil)
}

func wantTransferRevertSkipped(t *testing.T, s *site, who browser, book string, saved reply, action string) {
	t.Helper()
	group := itineraryChange(t, s, who, book, saved)
	wantFields(t, group, object{"status": "applied", "op_count": 1})
	op := rowsOf(t, group, "ops", 1)[0]
	wantFields(t, op, object{"entity": "transfer", "entity_id": saved.body["id"], "action": action, "reverted": false})
	before := map[string]object{}
	for _, read := range []string{"getSettlement", "listBalances", "listChanges"} {
		before[read] = s.call(t, who, read, book, "", 200).body
	}
	undo := s.call(t, who, "revertChangeSet", book+"/"+saved.header.Get("X-Change-Set"), "", 200)
	if undo.header.Get("X-Change-Set") != "" {
		t.Fatal("skipped reversal returned a change set header")
	}
	wantFields(t, undo.body, object{"change_set": nil})
	wantFields(t, rowsOf(t, undo.body, "results", 1)[0], object{"op_id": op["id"], "outcome": "skipped", "reason": "changed_since"})
	for read, previous := range before {
		wantFields(t, s.call(t, who, read, book, "", 200).body, previous)
	}
}

func TestLedgerSentTransferRevertMatchesDelete(t *testing.T) {
	s, recipient, book, to := newItinerary(t)
	payer, from := itineraryPeer(t, s, recipient, book)
	s.call(t, recipient, "createExpense", book, ledgerExpense, 201)
	third := s.login(t, "团团")
	s.call(t, third, "acceptInvite", openInvite(t, s, recipient, book), "", 201)
	debt := s.call(t, payer, "listBalances", book, "", 200).body
	wantMoney(t, debt, "my_net", "CNY", -100)
	initial := s.call(t, recipient, "getSettlement", book, "", 200).body
	wantSuggestion(t, rowsOf(t, initial, "transfers", 1)[0], from, to, 100)
	check := func(mark reply) {
		t.Helper()
		wantFields(t, s.call(t, payer, "listBalances", book, "", 200).body, debt)
		wantFields(t, s.call(t, recipient, "getSettlement", book, "", 200).body, initial)
		key := book + "/" + textField(t, mark.body, "id")
		wantProblem(t, s.call(t, recipient, "confirmTransfer", key, "", 404, "If-Match", `"1"`), "not_found", nil)
		rowsOf(t, s.call(t, recipient, "listTrash", book, "", 200).body, "items", 0)
		wantAttention(t, s, recipient)
	}
	input := ledgerTransfer(from, to, 100)
	first := s.call(t, payer, "markTransferSent", book, input, 201)
	revertSentTransfer(t, s, payer, book, from, first)
	check(first)
	second := s.call(t, payer, "markTransferSent", book, input, 201)
	wantTransferRevertSkipped(t, s, third, book, second, "create")
	key := textField(t, second.body, "id")
	wantProblem(t, s.call(t, third, "cancelTransfer", book+"/"+key, "", 403, "If-Match", `"1"`), "forbidden", nil)
	wantFields(t, s.call(t, recipient, "getSettlement", book, "", 200).body, object{"settled": false, "transfers": []any{second.body}})
	wantAttention(t, s, recipient, transferAlert(book, key, from))
	wantTransferCanceled(t, s, payer, book, from, second)
	check(second)
}

func TestLedgerProxySentTransferRevertRights(t *testing.T) {
	for _, tc := range []struct {
		name           string
		claim, byPayer bool
	}{
		{"marker", false, false},
		{"marker_after_claim", true, false},
		{"payer_after_claim", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, recipient, book, to := newItinerary(t)
			from := textField(t, s.call(t, recipient, "createMember", book, `{"name":"团团"}`, 201).body, "id")
			s.call(t, recipient, "createExpense", book, ledgerExpense, 201)
			marker, markerID := itineraryPeer(t, s, recipient, book)
			debt := s.call(t, recipient, "listBalances", book, "", 200).body
			initial := s.call(t, recipient, "getSettlement", book, "", 200).body
			wantSuggestion(t, rowsOf(t, initial, "transfers", 1)[0], from, to, 100)
			input := ledgerTransfer(from, to, 100)
			mark := s.call(t, marker, "markTransferSent", book, input, 201)
			wantFields(t, mark.body, object{"from_member_id": from, "to_member_id": to, "updated_by_member_id": markerID})
			who, actor := marker, markerID
			if tc.claim {
				payer := s.login(t, "团团")
				joined := s.call(t, payer, "acceptInvite", openInvite(t, s, recipient, book), ledgerInput(t, object{"member_id": from}), 200)
				wantFields(t, joined.body, object{"member_id": from})
				if tc.byPayer {
					who, actor = payer, from
				}
			}
			revertSentTransfer(t, s, who, book, actor, mark)
			wantFields(t, s.call(t, recipient, "listBalances", book, "", 200).body, debt)
			wantFields(t, s.call(t, recipient, "getSettlement", book, "", 200).body, initial)
			wantAttention(t, s, recipient)
			if !tc.claim {
				// Being allowed to mark for this payer grants no rights over another member's mark.
				second := s.call(t, marker, "markTransferSent", book, input, 201)
				wantTransferRevertSkipped(t, s, recipient, book, second, "create")
				wantTransferCanceled(t, s, marker, book, markerID, second)
				wantFields(t, s.call(t, recipient, "getSettlement", book, "", 200).body, initial)
			}
		})
	}
}

func TestLedgerTwoStepReceiptSkipsBothTransferReverts(t *testing.T) {
	s, recipient, book, to := newItinerary(t)
	payer, from := itineraryPeer(t, s, recipient, book)
	s.call(t, recipient, "createExpense", book, ledgerExpense, 201)
	mark := s.call(t, payer, "markTransferSent", book, ledgerTransfer(from, to, 100), 201)
	wantFields(t, mark.body, object{"status": "sent", "version": 1})
	path := book + "/" + textField(t, mark.body, "id")
	confirmation := s.call(t, recipient, "confirmTransfer", path, "", 200, "If-Match", `"1"`)
	wantFields(t, confirmation.body, object{"id": mark.body["id"], "status": "confirmed", "version": 2})
	wantTransferRevertSkipped(t, s, payer, book, mark, "create")
	wantTransferRevertSkipped(t, s, recipient, book, confirmation, "update")
	wantFields(t, s.call(t, recipient, "getSettlement", book, "", 200).body, object{"settled": true, "transfers": []any{confirmation.body}})
	balances := s.call(t, payer, "listBalances", book, "", 200).body
	wantFields(t, balances, object{"settled": true})
	wantMoney(t, balances, "my_net", "CNY", 0)
	wantAttention(t, s, recipient)
}

func TestLedgerSettledBookHoldsOnlyBatchTouchingSharedExpenses(t *testing.T) {
	v := visit(t)
	peer := textField(t, obj(t, v.call(t, v.peer, "getBook", v.book, "", 200).body["book"]), "me")
	v.call(t, v.owner, "createExpense", v.book, ledgerExpense, 201)
	mark := v.call(t, v.peer, "markTransferSent", v.book, ledgerTransfer(peer, v.member, 100), 201)
	v.call(t, v.owner, "confirmTransfer", v.book+"/"+textField(t, mark.body, "id"), "", 200, "If-Match", `"1"`)
	wantFields(t, v.call(t, v.owner, "getSettlement", v.book, "", 200).body, object{"settled": true})

	ops := []object{
		{"tool": "add_item", "arguments": object{"date": "2026-12-01", "title": "雾川"}},
		{"tool": "add_expense", "arguments": object{
			"amount": object{"amount": 60, "currency": "CNY"}, "split": object{"mode": "personal", "parts": []object{}},
		}},
	}
	args := object{"book_id": v.book, "ops": ops, "summary": "示例之旅"}
	live := v.tool(t, "apply_changes", args, "")
	saved := rowsOf(t, live, "results", 2)
	wantFields(t, saved[0], object{"title": "雾川", "version": 1})
	wantFields(t, obj(t, saved[1]["split"]), object{"mode": "personal"})
	check := func(items, ownExpenses, peerExpenses, spent int, settled bool) {
		t.Helper()
		v.wantDay(t, "2026-12-01", items)
		rowsOf(t, v.call(t, v.owner, "listExpenses", v.book, "", 200).body, "items", ownExpenses)
		rowsOf(t, v.call(t, v.peer, "listExpenses", v.book, "", 200).body, "items", peerExpenses)
		balances := v.call(t, v.owner, "listBalances", v.book, "", 200).body
		wantMoney(t, balances, "my_spent", "CNY", spent)
		wantFields(t, balances, object{"settled": settled})
	}
	check(1, 2, 1, 160, true)
	// Only the final operation changes the shared ledger. It must hold both earlier operations too.
	args["ops"] = append(ops, object{"tool": "add_expense", "arguments": object{"amount": object{"amount": 200, "currency": "CNY"}}})
	group := v.held(t, "apply_changes", args)
	path := v.book + "/" + group
	pending := v.call(t, v.owner, "getChangeSet", path, "", 200).body
	wantFields(t, pending, object{"status": "held", "op_count": 3})
	proposed := rowsOf(t, pending, "ops", 3)
	for i, read := range []string{"getItem", "getExpense", "getExpense"} {
		key := v.book + "/" + textField(t, proposed[i], "entity_id")
		wantProblem(t, v.call(t, v.owner, read, key, "", 404), "not_found", nil)
	}
	check(1, 2, 1, 160, true)
	applied := v.call(t, v.owner, "confirmChangeSet", path, "", 200).body
	wantFields(t, applied, object{"id": group, "status": "applied", "op_count": 3})
	for i, op := range rowsOf(t, applied, "ops", 3) {
		wantFields(t, op, object{"id": proposed[i]["id"], "entity_id": proposed[i]["entity_id"], "action": "create"})
	}
	check(2, 4, 2, 320, false)
}
