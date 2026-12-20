//go:build integration

package contract_test

import (
	"strings"
	"testing"
)

func transferAlert(id, transfer, actor string) object {
	return object{
		"kind": "transfer_to_confirm", "subject": nil, "date": nil, "actor_member_id": actor,
		"target": object{"book_id": id, "type": "transfer", "id": transfer},
	}
}

func wantSuggestion(t *testing.T, row object, from, to string, amount int) {
	t.Helper()
	wantFields(t, row, object{"from_member_id": from, "to_member_id": to, "status": "suggested", "id": nil, "version": nil})
	wantMoney(t, row, "amount", "CNY", amount)
}

func wantTransferCanceled(t *testing.T, s *site, who browser, id, actor string, marked reply) {
	t.Helper()
	key := textField(t, marked.body, "id")
	path := id + "/" + key
	wantProblem(t, s.call(t, who, "cancelTransfer", path, "", 409, "If-Match", `"2"`), "version_conflict", object{"current": marked.body})
	canceled := s.call(t, who, "cancelTransfer", path, "", 204, "If-Match", `"1"`)
	if canceled.header.Get("X-Change-Set") == marked.header.Get("X-Change-Set") {
		t.Fatal("cancellation reused the mark's change set")
	}
	group := itineraryChange(t, s, who, id, canceled)
	wantFields(t, group, object{"status": "applied", "op_count": 1})
	wantFields(t, obj(t, group["actor"]), object{"via": "web", "member_id": actor})
	wantFields(t, rowsOf(t, group, "ops", 1)[0], object{"entity": "transfer", "entity_id": key, "action": "delete"})
	wantProblem(t, s.call(t, who, "cancelTransfer", path, "", 404, "If-Match", `"1"`), "not_found", nil)
}

func TestLedgerDepartureKeepsDebtAndAllowsActivePeerToSettle(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	first := s.call(t, a, "createExpense", id, ledgerExpense, 201)
	s.call(t, a, "leaveBook", id, "", 200, "If-Match", `"1"`)
	body := s.call(t, b, "listBalances", id, "", 200).body
	balances := rowsOf(t, body, "balances", 2)
	wantLedgerBalance(t, balances[0], me, 200, 100, 100, 0)
	wantLedgerBalance(t, balances[1], peer, 0, 100, -100, 0)
	wantFields(t, body, object{"settled": false, "suggested_payer_member_id": nil})
	suggestion := rowsOf(t, s.call(t, b, "getSettlement", id, "", 200).body, "transfers", 1)[0]
	wantSuggestion(t, suggestion, peer, me, 100)
	wantProblem(t, s.call(t, a, "markTransferSent", id, ledgerTransfer(me, peer, 100), 404), "not_found", nil)
	wantProblem(t, s.call(t, a, "listBalances", id, "", 404), "not_found", nil)
	path := id + "/" + textField(t, first.body, "id")
	edit := s.call(t, b, "patchExpense", path, `{"description":"星原"}`, 200, "If-Match", `"1"`)
	wantFields(t, edit.body, object{"split": first.body["split"], "payers": first.body["payers"]})
	wantFields(t, s.call(t, b, "listBalances", id, "", 200).body, body)
	paid := s.call(t, b, "markTransferSent", id, ledgerTransfer(peer, me, 100), 201)
	wantFields(t, paid.body, object{"status": "confirmed", "version": 1, "from_member_id": peer, "to_member_id": me})
	wantFields(t, s.call(t, b, "getSettlement", id, "", 200).body, object{"settled": true, "transfers": []any{paid.body}})
	wantTransferCanceled(t, s, b, id, peer, paid)
	wantFields(t, s.call(t, b, "listBalances", id, "", 200).body, body)
	proxy := s.call(t, b, "markTransferSent", id, ledgerTransfer(me, peer, 100), 201)
	wantFields(t, proxy.body, object{"status": "sent", "version": 1, "from_member_id": me, "to_member_id": peer, "updated_by_member_id": peer})
	wantTransferCanceled(t, s, b, id, peer, proxy)
	wantFields(t, rowsOf(t, s.call(t, b, "getSettlement", id, "", 200).body, "transfers", 1)[0], suggestion)
	t.Log("departed account denied, active peer settled debt in one step and canceled it, then marked for departed payer and canceled the pending transfer")
}

func TestLedgerSentTransferReservesAmountUntilPayerCancels(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	s.call(t, b, "createExpense", id, ledgerExpense, 201)
	debt := s.call(t, a, "listBalances", id, "", 200).body
	wantMoney(t, debt, "my_net", "CNY", -100)
	initial := s.call(t, a, "getSettlement", id, "", 200).body
	wantFields(t, initial, object{"settled": false})
	wantSuggestion(t, rowsOf(t, initial, "transfers", 1)[0], me, peer, 100)
	in := ledgerTransfer(me, peer, 40)
	wantProblem(t, s.call(t, b, "markTransferSent", id, in, 403), "forbidden", nil)
	wantInvalid(t, s.call(t, a, "markTransferSent", id, ledgerTransfer(me, me, 40), 400), "to_member_id")
	wantInvalid(t, s.call(t, a, "markTransferSent", id, strings.Replace(in, "CNY", "JPY", 1), 400), "amount")
	sent := s.call(t, a, "markTransferSent", id, in, 201, "Idempotency-Key", "payment")
	wantReplay(t, sent, s.call(t, a, "markTransferSent", id, in, 201, "Idempotency-Key", "payment"))
	wantFields(t, sent.body, object{"book_id": id, "from_member_id": me, "to_member_id": peer, "version": 1, "status": "sent", "updated_by_member_id": me})
	wantMoney(t, sent.body, "amount", "CNY", 40)
	transfer := textField(t, sent.body, "id")
	path := id + "/" + transfer
	for _, version := range []string{`"1"`, `"2"`} {
		wantProblem(t, s.call(t, b, "cancelTransfer", path, "", 403, "If-Match", version), "forbidden", nil)
		wantProblem(t, s.call(t, a, "confirmTransfer", path, "", 403, "If-Match", version), "forbidden", nil)
	}
	wantFields(t, s.call(t, a, "listBalances", id, "", 200).body, debt)
	reserved := rowsOf(t, s.call(t, b, "getSettlement", id, "", 200).body, "transfers", 2)
	wantSuggestion(t, reserved[0], me, peer, 60)
	wantFields(t, reserved[1], sent.body)
	wantAttention(t, s, a)
	wantAttention(t, s, b, transferAlert(id, transfer, me))
	canceled := s.call(t, a, "cancelTransfer", path, "", 204, "If-Match", `"1"`)
	op := rowsOf(t, itineraryChange(t, s, b, id, canceled), "ops", 1)[0]
	wantFields(t, op, object{"entity": "transfer", "entity_id": transfer, "action": "delete"})
	wantProblem(t, s.call(t, b, "confirmTransfer", path, "", 404, "If-Match", `"1"`), "not_found", nil)
	wantFields(t, s.call(t, b, "getSettlement", id, "", 200).body, initial)
	rowsOf(t, s.call(t, b, "listTrash", id, "", 200).body, "items", 0)
	wantAttention(t, s, b)
}

func TestLedgerOnlyReceiptSettlesAndNewSpendingReopens(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	s.call(t, b, "createExpense", id, ledgerExpense, 201)
	sent := s.call(t, a, "markTransferSent", id, ledgerTransfer(me, peer, 100), 201)
	path := id + "/" + textField(t, sent.body, "id")
	waiting := s.call(t, b, "getSettlement", id, "", 200).body
	wantFields(t, waiting, object{"settled": false, "transfers": []any{sent.body}})
	due := s.call(t, b, "listBalances", id, "", 200).body
	wantFields(t, due, object{"settled": false, "suggested_payer_member_id": me})
	wantMoney(t, due, "my_net", "CNY", 100)
	retry := func() reply {
		t.Helper()
		return s.call(t, b, "confirmTransfer", path, "", 200, "If-Match", `"1"`, "Idempotency-Key", "receipt")
	}
	confirmed := retry()
	wantReplay(t, confirmed, retry())
	wantFields(t, confirmed.body, object{
		"id": sent.body["id"], "version": 2, "status": "confirmed", "updated_by_member_id": peer,
		"from_member_id": me, "to_member_id": peer, "amount": sent.body["amount"],
	})
	wantProblem(t, s.call(t, b, "confirmTransfer", path, "", 409, "If-Match", `"1"`), "version_conflict", object{"current": confirmed.body})
	wantProblem(t, s.call(t, a, "cancelTransfer", path, "", 409, "If-Match", `"1"`), "version_conflict", object{"current": confirmed.body})
	wantRule(t, s.call(t, b, "confirmTransfer", path, "", 422, "If-Match", `"2"`), "not_sent")
	wantRule(t, s.call(t, a, "cancelTransfer", path, "", 422, "If-Match", `"2"`), "already_confirmed")
	t.Log("two-step confirmation blocked cancellation with 422 already_confirmed")
	undo := s.call(t, a, "revertChangeSet", id+"/"+confirmed.header.Get("X-Change-Set"), "", 200)
	wantFields(t, undo.body, object{"change_set": nil})
	wantFields(t, rowsOf(t, undo.body, "results", 1)[0], object{"outcome": "skipped", "reason": "changed_since"})
	wantFields(t, s.call(t, b, "getSettlement", id, "", 200).body, object{"settled": true, "transfers": []any{confirmed.body}})
	balances := s.call(t, a, "listBalances", id, "", 200).body
	wantFields(t, balances, object{"settled": true})
	rows := rowsOf(t, balances, "balances", 2)
	wantLedgerBalance(t, rows[0], me, 0, 100, 0, 0)
	wantLedgerBalance(t, rows[1], peer, 200, 100, 0, 0)
	wantAttention(t, s, b)
	s.call(t, a, "createExpense", id, ledgerExpense, 201)
	again := s.call(t, a, "getSettlement", id, "", 200).body
	wantFields(t, again, object{"settled": false})
	payments := rowsOf(t, again, "transfers", 2)
	wantSuggestion(t, payments[0], peer, me, 100)
	wantFields(t, payments[1], confirmed.body)
}

func TestLedgerUnclaimedPayerProxyAndUnclaimedRecipient(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	guest := textField(t, s.call(t, a, "createMember", id, `{"name":"团团"}`, 201).body, "id")
	immediate := s.call(t, a, "markTransferSent", id, ledgerTransfer(me, guest, 100), 201)
	wantFields(t, immediate.body, object{"from_member_id": me, "to_member_id": guest, "status": "confirmed", "version": 1})
	first := id + "/" + textField(t, immediate.body, "id")
	wantProblem(t, s.call(t, b, "cancelTransfer", first, "", 403, "If-Match", `"1"`), "forbidden", nil)
	wantAttention(t, s, a)
	wantAttention(t, s, b)
	wantTransferCanceled(t, s, a, id, me, immediate)
	proxy := s.call(t, b, "markTransferSent", id, ledgerTransfer(guest, me, 100), 201)
	wantFields(t, proxy.body, object{"from_member_id": guest, "to_member_id": me, "status": "sent", "version": 1, "updated_by_member_id": peer})
	transfer := textField(t, proxy.body, "id")
	path := id + "/" + transfer
	wantAttention(t, s, a, transferAlert(id, transfer, peer))
	wantAttention(t, s, b)
	wantProblem(t, s.call(t, a, "cancelTransfer", path, "", 403, "If-Match", `"1"`), "forbidden", nil)
	wantProblem(t, s.call(t, b, "confirmTransfer", path, "", 403, "If-Match", `"1"`), "forbidden", nil)
	wantTransferCanceled(t, s, b, id, peer, proxy)
	wantAttention(t, s, a)
	next := s.call(t, b, "markTransferSent", id, ledgerTransfer(guest, me, 100), 201)
	path = id + "/" + textField(t, next.body, "id")
	received := s.call(t, a, "confirmTransfer", path, "", 200, "If-Match", `"1"`)
	wantFields(t, received.body, object{"status": "confirmed", "version": 2, "updated_by_member_id": me})
	wantRule(t, s.call(t, b, "cancelTransfer", path, "", 422, "If-Match", `"2"`), "already_confirmed")
	wantAttention(t, s, a)
	t.Log("proxy marker could cancel sent with 204, recipient was forbidden, two-step confirmation then blocked the marker's cancellation")
	// Once the name is claimed, the same proxy request must be rejected.
	c := s.login(t, "团团")
	token := openInvite(t, s, a, id)
	s.call(t, c, "acceptInvite", token, ledgerInput(t, object{"member_id": guest}), 200)
	wantProblem(t, s.call(t, b, "markTransferSent", id, ledgerTransfer(guest, me, 100), 403), "forbidden", nil)
	self := s.call(t, c, "markTransferSent", id, ledgerTransfer(guest, me, 100), 201)
	wantFields(t, self.body, object{"updated_by_member_id": guest, "status": "sent"})
	wantAttention(t, s, a, transferAlert(id, textField(t, self.body, "id"), guest))
}
