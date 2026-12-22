//go:build integration

package contract_test

import (
	"net/http/httptest"
	"testing"
)

func TestConcurrentMarksReturnExistingTransferAndAllowNextAfterReceipt(t *testing.T) {
	s, a, book, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, book)
	input := ledgerTransfer(me, peer, 100)
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		req := s.request(t, a, "markTransferSent", book, input)
		go func() {
			w := httptest.NewRecorder()
			s.handler.ServeHTTP(w, req)
			results <- w
		}()
	}
	first, duplicate := <-results, <-results
	if duplicate.Code == 201 {
		first, duplicate = duplicate, first
	}
	sent := s.check(t, "markTransferSent", first, 201)
	conflict := s.check(t, "markTransferSent", duplicate, 422)
	wantProblem(t, conflict, "transfer_already_sent", object{"current": sent.body})
	if conflict.header.Get("X-Change-Set") != "" {
		t.Fatal("duplicate created a change set")
	}
	wantProblem(t, s.call(t, b, "markTransferSent", book, input, 403), "forbidden", nil)
	s.call(t, b, "confirmTransfer", book+"/"+textField(t, sent.body, "id"), "", 200, "If-Match", `"1"`)
	next := s.call(t, a, "markTransferSent", book, input, 201)
	if next.body["id"] == sent.body["id"] {
		t.Fatal("reused a confirmed record")
	}
}

func TestShrinkingExpenseBelowTaxIncludedRollsBack(t *testing.T) {
	s, a, book, me := newItinerary(t)
	tr := ledgerRefund(me, 11000)
	tr["status"], tr["refunded"] = "refunded", object{"currency": "JPY", "amount": 1000}
	input := object{"amount": object{"currency": "JPY", "amount": 11000}, "tax_refund": tr}
	saved := s.call(t, a, "createExpense", book, ledgerInput(t, input), 201)
	path := book + "/" + textField(t, saved.body, "id")
	wantRule(t, s.call(t, a, "patchExpense", path, `{"amount":{"amount":500,"currency":"JPY"}}`, 422, "If-Match", `"1"`), "tax_included_exceeds_amount")
	wantFields(t, s.call(t, a, "getExpense", path, "", 200).body, saved.body)
	s.call(t, a, "patchExpense", path, `{"amount":{"amount":500,"currency":"JPY"},"tax_refund":null}`, 200, "If-Match", `"1"`)
}
