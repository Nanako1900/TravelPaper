//go:build integration

package contract_test

import (
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

const receiptAction = "recordTransferReceived"

func TestReceiptRequiresMembershipHumanRecipientAndValidKeyAcrossTransports(t *testing.T) {
	v := visitWithApp(t, nativeSettings())
	token := v.nativeDev(t, "阿树", "示例设备")
	from := textField(t, obj(t, v.call(t, v.peer, "getBook", v.book, "", 200).body["book"]), "me")
	body := ledgerTransfer(from, v.member, 100)
	v.call(t, v.owner, "createExpense", v.book, ledgerExpense, 201)
	other := v.login(t, "团团")
	otherBook := v.call(t, other, "createBook", "", exampleBook, 201)
	foreign := textField(t, otherBook.body, "me")
	before := v.call(t, v.owner, "listChanges", v.book, "", 200).body
	key := []string{"Idempotency-Key", "example-receipt"}
	wantProblem(t, v.call(t, browser{}, receiptAction, v.book, body, 401, key...), "unauthenticated", nil)
	wantProblem(t, v.call(t, browser{token: v.owner.token}, receiptAction, v.book, body, 403, key...), "forbidden", nil)
	wantProblem(t, v.call(t, other, receiptAction, v.book, body, 404, key...), "not_found", nil)
	wantProblem(t, v.native(t, token, receiptAction, textField(t, otherBook.body, "id"), body, 404, key...), "not_found", nil)
	for _, in := range []string{ledgerTransfer(foreign, v.member, 100), ledgerTransfer(from, foreign, 100)} {
		wantProblem(t, v.call(t, v.owner, receiptAction, v.book, in, 404, key...), "not_found", nil)
	}
	wantProblem(t, v.call(t, v.peer, receiptAction, v.book, body, 403, key...), "forbidden", nil)
	for _, headers := range [][]string{nil, {"Idempotency-Key", ""}, {"Idempotency-Key", "bad key"}, {"Idempotency-Key", "one", "Idempotency-Key", "two"}} {
		wantInvalid(t, v.call(t, v.owner, receiptAction, v.book, body, 400, headers...), "Idempotency-Key")
	}
	wantInvalid(t, v.native(t, token, receiptAction, v.book, body, 400), "Idempotency-Key")
	wantInvalid(t, v.call(t, v.owner, receiptAction, v.book, body, 400, "Idempotency-Key", "x", "If-Match", `"1"`), "If-Match")
	for _, session := range []browser{{}, v.owner} {
		wantProblem(t, v.call(t, session, receiptAction, v.book, body, 403, append(v.bearer(), key...)...), "human_only", nil)
	}
	for _, name := range v.tools(t, false) {
		if name == "record_transfer_received" || name == receiptAction {
			t.Fatal("direct receipt exposed via MCP")
		}
	}
	v.tool(t, "apply_changes", object{"book_id": v.book, "ops": []object{{"tool": "record_transfer_received",
		"arguments": object{"from_member_id": from, "to_member_id": v.member, "amount": object{"amount": 100, "currency": "CNY"}}}}}, "invalid_request")
	wantRule(t, v.native(t, token, receiptAction, v.book, ledgerTransfer(from, v.member, 101), 422, key...), "receipt_exceeds_balance")
	wantFields(t, v.call(t, v.owner, "listChanges", v.book, "", 200).body, before)
	made := v.native(t, token, receiptAction, v.book, body, 201, key...)
	wantReplay(t, made, v.call(t, v.owner, receiptAction, v.book, body, 201, key...))
	wantRule(t, v.call(t, v.owner, receiptAction, v.book, ledgerTransfer(from, v.member, 99), 422, key...), "idempotency_key_reused")
	wantProblem(t, v.call(t, browser{}, receiptAction, v.book, body, 403, append(v.bearer(), key...)...), "human_only", nil)
	wantProblem(t, v.call(t, v.peer, "cancelTransfer", v.book+"/"+textField(t, made.body, "id"), "", 403, "If-Match", `"1"`), "forbidden", nil)
	wantTransferRevertSkipped(t, v.site, v.peer, v.book, made, "create")
	v.call(t, v.owner, "archiveBook", v.book, "", 200, "If-Match", `"1"`)
	wantProblem(t, v.native(t, token, receiptAction, v.book, body, 409, "Idempotency-Key", "new"), "book_archived", nil)
	wantAttention(t, v.site, v.peer)
}

func TestReceiptMatchesSentAmountAndKeepsTwoStepHistory(t *testing.T) {
	s, payer, book, from := newItinerary(t)
	recipient, to := itineraryPeer(t, s, payer, book)
	s.call(t, recipient, "createExpense", book, ledgerExpense, 201)
	in := func(amount int) string { return ledgerTransfer(from, to, amount) }
	a := s.call(t, payer, "markTransferSent", book, in(30), 201)
	b := s.call(t, payer, "markTransferSent", book, in(70), 201)
	before := s.call(t, recipient, "listChanges", book, "", 200).body
	first := a
	if textField(t, b.body, "id") < textField(t, a.body, "id") {
		first = b
	}
	mismatch := s.call(t, recipient, receiptAction, book, in(100), 422, "Idempotency-Key", "mismatch")
	wantProblem(t, mismatch, "transfer_already_sent", object{"current": first.body})
	wantFields(t, s.call(t, recipient, "listChanges", book, "", 200).body, before)
	received := s.call(t, recipient, receiptAction, book, in(70), 200, "Idempotency-Key", "confirm")
	wantFields(t, received.body, object{"status": "confirmed", "id": b.body["id"], "version": 2, "updated_by_member_id": to})
	wantReplay(t, received, s.call(t, recipient, receiptAction, book, in(70), 200, "Idempotency-Key", "confirm"))
	path := book + "/" + textField(t, received.body, "id")
	wantRule(t, s.call(t, payer, "cancelTransfer", path, "", 422, "If-Match", `"2"`), "already_confirmed")
	wantTransferRevertSkipped(t, s, recipient, book, received, "update")
	wantTransferRevertSkipped(t, s, payer, book, b, "create")
	alert := transferAlert(book, textField(t, received.body, "id"), to)
	alert["kind"] = "transfer_received"
	wantAttention(t, s, payer, alert)
	wantAttention(t, s, recipient, transferAlert(book, textField(t, a.body, "id"), from))
	s.call(t, recipient, receiptAction, book, in(30), 200, "Idempotency-Key", "rest")
	wantFields(t, s.call(t, recipient, "getSettlement", book, "", 200).body, object{"settled": true})
	var total int
	testdb.Require(t, s.pool.QueryRow(t.Context(), "SELECT count(*) FROM tp_transfers WHERE book_id=$1", book).Scan(&total))
	if total != 2 {
		t.Fatal("expected exactly the two original transfers")
	}
}

func TestDirectReceiptUndoRedoAndNewerDebtLimit(t *testing.T) {
	s, payer, book, from := newItinerary(t)
	recipient, to := itineraryPeer(t, s, payer, book)
	s.call(t, recipient, "createExpense", book, ledgerExpense, 201)
	body := ledgerTransfer(from, to, 100)
	first := s.call(t, recipient, receiptAction, book, body, 201, "Idempotency-Key", "first")
	invert := func(original reply, outcome string, reason any) reply {
		t.Helper()
		got := s.call(t, recipient, "revertChangeSet", book+"/"+original.header.Get("X-Change-Set"), "", 200)
		wantFields(t, rowsOf(t, got.body, "results", 1)[0], object{"outcome": outcome, "reason": reason})
		return got
	}
	undo := invert(first, "reverted", nil)
	wantAttention(t, s, payer)
	invert(undo, "reverted", nil)
	row := rowsOf(t, s.call(t, payer, "getSettlement", book, "", 200).body, "transfers", 1)[0]
	wantFields(t, row, object{"id": first.body["id"], "version": 3, "status": "confirmed"})
	removed := s.call(t, recipient, "cancelTransfer", book+"/"+textField(t, row, "id"), "", 204, "If-Match", `"3"`)
	second := s.call(t, recipient, receiptAction, book, body, 201, "Idempotency-Key", "second")
	invert(removed, "skipped", "changed_since")
	wantFields(t, s.call(t, payer, "getSettlement", book, "", 200).body, object{"settled": true, "transfers": []any{second.body}})
}

func TestConcurrentReceiptRequestsAreBoundedAndReplayOneWrite(t *testing.T) {
	for _, same := range []bool{true, false} {
		s, payer, book, from := newItinerary(t)
		recipient, to := itineraryPeer(t, s, payer, book)
		s.call(t, recipient, "createExpense", book, ledgerExpense, 201)
		body := ledgerTransfer(from, to, 100)
		keys := []string{"request-a", "request-b"}
		if same {
			keys[1] = keys[0]
		}
		out := []*httptest.ResponseRecorder{httptest.NewRecorder(), httptest.NewRecorder()}
		start := make(chan struct{})
		var done sync.WaitGroup
		for i, key := range keys {
			r := s.request(t, recipient, receiptAction, book, body, "Idempotency-Key", key)
			done.Go(func() { <-start; s.handler.ServeHTTP(out[i], r) })
		}
		close(start)
		done.Wait()
		if out[0].Code != 201 {
			slices.Reverse(out)
		}
		saved := s.check(t, receiptAction, out[0], 201)
		if same {
			wantReplay(t, saved, s.check(t, receiptAction, out[1], 201))
		} else {
			wantRule(t, s.check(t, receiptAction, out[1], 422), "receipt_exceeds_balance")
		}
		wantFields(t, s.call(t, payer, "getSettlement", book, "", 200).body, object{"settled": true, "transfers": []any{saved.body}})
	}
}
