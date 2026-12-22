//go:build integration

package contract_test

import (
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
)

// A former member can withdraw this payment, but cannot read the book.
// Assert the complete response, including nested fields and nullable text.
func wantOnlyWithdrawal(t *testing.T, mark, inverse reply, originalOp object) {
	t.Helper()
	group := obj(t, inverse.body["change_set"])
	op := rowsOf(t, group, "ops", 1)[0]
	fields := []any{}
	for _, key := range []string{"amount", "from_member_id", "status", "to_member_id"} {
		fields = append(fields, object{"name": key, "before": mark.body[key], "after": nil})
	}
	want := object{
		"results": []any{object{"op_id": originalOp["id"], "outcome": "reverted", "reason": nil}},
		"change_set": object{
			"id": inverse.header.Get("X-Change-Set"), "book_id": mark.body["book_id"],
			"created_at": textField(t, group, "created_at"), "status": "applied", "summary": nil, "pre_snapshot_id": nil,
			"actor":    object{"member_id": mark.body["from_member_id"], "via": "web", "ai_connection_id": nil, "client_name": nil},
			"op_count": float64(1), "ops": []any{object{
				"id": textField(t, op, "id"), "entity": "transfer", "entity_id": mark.body["id"],
				"action": "delete", "title": nil, "reverted": false, "fields": fields,
			}},
		},
	}
	if !reflect.DeepEqual(inverse.body, want) {
		t.Fatal("departed payer response must contain only this transfer deletion and its change metadata")
	}
}

func TestDepartedPayerWithdrawsOnlyOwnPendingMark(t *testing.T) {
	v := visit(t)
	from, third, _ := v.ledgerMembers(t)
	mark := func(amount int, headers ...string) reply {
		t.Helper()
		return v.call(t, v.peer, "markTransferSent", v.book, ledgerTransfer(from, v.member, amount), 201, headers...)
	}
	transfer := func(m reply) string { return v.book + "/" + textField(t, m.body, "id") }
	group := func(m reply) string { return v.book + "/" + m.header.Get("X-Change-Set") }
	direct, revert, confirmed, mixed := mark(101), mark(102), mark(103), mark(104)
	op := rowsOf(t, itineraryChange(t, v.site, v.peer, v.book, revert), "ops", 1)[0]
	extra := mark(105, "X-Change-Set", mixed.header.Get("X-Change-Set"))
	v.call(t, v.owner, "confirmTransfer", transfer(confirmed), "", 200, "If-Match", `"1"`)
	v.releaseLedgerPeer(t, from, third, "left")
	// Once the payer is absent, an active member can mark on their behalf.
	// That does not turn the proxy's mark into the departed account's own.
	proxy := v.call(t, third, "markTransferSent", v.book, ledgerTransfer(from, v.member, 100), 201)
	denied := func(op, path string, headers ...string) {
		t.Helper()
		wantProblem(t, v.call(t, v.peer, op, path, "", 404, headers...), "not_found", nil)
	}
	for _, p := range []string{"getBook", "listChanges", "getSettlement"} {
		denied(p, v.book)
	}
	denied("getChangeSet", group(revert))
	wantProblem(t, v.call(t, v.peer, "revertChangeSet", group(revert), ledgerInput(t, object{"op_ids": []any{op["id"]}}), 404), "not_found", nil)
	denied("cancelTransfer", transfer(direct), "If-Match", `"2"`)
	denied("cancelTransfer", transfer(direct), "If-Match", `"1"`, "X-Change-Set", mixed.header.Get("X-Change-Set"))
	denied("cancelTransfer", transfer(proxy), "If-Match", `"1"`)
	denied("cancelTransfer", transfer(confirmed), "If-Match", `"2"`)
	denied("confirmTransfer", transfer(direct), "If-Match", `"1"`)
	for _, m := range []reply{confirmed, proxy, mixed} {
		denied("revertChangeSet", group(m))
	}
	check := func(m, inverse reply) {
		t.Helper()
		g := itineraryChange(t, v.site, v.owner, v.book, inverse)
		wantFields(t, g, object{"op_count": 1, "status": "applied"})
		wantFields(t, obj(t, g["actor"]), object{"member_id": from, "via": "web"})
		wantFields(t, rowsOf(t, g, "ops", 1)[0], object{"entity": "transfer", "entity_id": m.body["id"], "action": "delete"})
		wantProblem(t, v.call(t, v.owner, "confirmTransfer", transfer(m), "", 404, "If-Match", `"1"`), "not_found", nil)
		denied("getChangeSet", group(inverse))
		denied("revertChangeSet", group(inverse))
		denied("getSettlement", v.book)
	}
	canceled := v.call(t, v.peer, "cancelTransfer", transfer(direct), "", 204, "If-Match", `"1"`)
	check(direct, canceled)
	inverse := v.call(t, v.peer, "revertChangeSet", group(revert), "", 200, "Idempotency-Key", "withdraw")
	wantOnlyWithdrawal(t, revert, inverse, op)
	check(revert, inverse)
	denied("revertChangeSet", group(revert), "Idempotency-Key", "withdraw")
	// DELETE selects just one transfer even if the creation group was larger.
	check(mixed, v.call(t, v.peer, "cancelTransfer", transfer(mixed), "", 204, "If-Match", `"1"`))
	for _, m := range []reply{extra, proxy} {
		receipt := v.call(t, v.owner, "confirmTransfer", transfer(m), "", 200, "If-Match", `"1"`)
		wantFields(t, receipt.body, object{"status": "confirmed"})
	}
}

func TestPaymentWithdrawalCannotBypassRemovalArchiveOrDeletion(t *testing.T) {
	for _, state := range []string{"removed", "unclaimed", "archived", "deleted"} {
		t.Run(state, func(t *testing.T) {
			v := visit(t)
			from, third, _ := v.ledgerMembers(t)
			m := v.call(t, v.peer, "markTransferSent", v.book, ledgerTransfer(from, v.member, 100), 201)
			switch state {
			case "removed", "unclaimed":
				v.releaseLedgerPeer(t, from, third, state)
			case "archived":
				v.releaseLedgerPeer(t, from, third, "left")
				v.call(t, v.owner, "archiveBook", v.book, "", 200, "If-Match", `"1"`)
			case "deleted":
				v.releaseLedgerPeer(t, from, third, "left")
				v.call(t, v.owner, "requestBookDeletion", v.book, "", 200, "If-Match", `"1"`)
				v.call(t, third, "approveBookDeletion", v.book, "", 200, "If-Match", `"2"`)
			}
			wantProblem(t, v.call(t, v.peer, "cancelTransfer", v.book+"/"+textField(t, m.body, "id"), "", 404, "If-Match", `"1"`), "not_found", nil)
			wantProblem(t, v.call(t, v.peer, "revertChangeSet", v.book+"/"+m.header.Get("X-Change-Set"), "", 404), "not_found", nil)
		})
	}
}
func TestDepartedWithdrawalRacesReceiptUnderTheBookLock(t *testing.T) {
	v := visit(t)
	from, third, _ := v.ledgerMembers(t)
	marks := make([]reply, 8)
	for i := range marks {
		marks[i] = v.call(t, v.peer, "markTransferSent", v.book, ledgerTransfer(from, v.member, 100+i), 201)
	}
	v.releaseLedgerPeer(t, from, third, "left")
	for i, m := range marks {
		path := v.book + "/" + textField(t, m.body, "id")
		cancel, confirm := httptest.NewRecorder(), httptest.NewRecorder()
		name, want := "cancelTransfer", 204
		request := v.request(t, v.peer, name, path, "", "If-Match", `"1"`)
		if i%2 == 1 {
			name, want = "revertChangeSet", 200
			request = v.request(t, v.peer, name, v.book+"/"+m.header.Get("X-Change-Set"), "")
		}
		receipt := v.request(t, v.owner, "confirmTransfer", path, "", "If-Match", `"1"`)
		start := make(chan struct{})
		var done sync.WaitGroup
		done.Go(func() { <-start; v.handler.ServeHTTP(cancel, request) })
		done.Go(func() { <-start; v.handler.ServeHTTP(confirm, receipt) })
		close(start)
		done.Wait()
		if cancel.Code == 404 {
			wantProblem(t, v.check(t, name, cancel, 404), "not_found", nil)
			wantFields(t, v.check(t, "confirmTransfer", confirm, 200).body, object{"status": "confirmed", "version": 2})
		} else {
			undo := v.check(t, name, cancel, want)
			if want == 200 {
				wantFields(t, rowsOf(t, undo.body, "results", 1)[0], object{"outcome": "reverted"})
			}
			wantProblem(t, v.check(t, "confirmTransfer", confirm, 404), "not_found", nil)
		}
	}
}
