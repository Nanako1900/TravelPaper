//go:build integration

package contract_test

import "testing"

func TestLedgerPeersCanCancelSentAfterPayerDeparture(t *testing.T) {
	for _, state := range []string{"left", "removed"} {
		t.Run(state, func(t *testing.T) {
			v := visit(t)
			from, third, thirdID := v.ledgerMembers(t)
			mark := func(amount int) reply {
				t.Helper()
				return v.call(t, v.peer, "markTransferSent", v.book, ledgerTransfer(from, v.member, amount), 201)
			}
			recipientDelete, recipientUndo, thirdDelete, thirdUndo := mark(100), mark(101), mark(102), mark(103)
			for _, who := range []browser{v.owner, third} {
				path := v.book + "/" + textField(t, recipientDelete.body, "id")
				wantProblem(t, v.call(t, who, "cancelTransfer", path, "", 403, "If-Match", `"1"`), "forbidden", nil)
				wantTransferRevertSkipped(t, v.site, who, v.book, recipientUndo, "create")
			}
			v.releaseLedgerPeer(t, from, third, state)
			path := v.book + "/" + textField(t, recipientDelete.body, "id")
			headers := append(v.bearer(), "If-Match", `"1"`)
			wantProblem(t, v.call(t, browser{}, "cancelTransfer", path, "", 403, headers...), "human_only", nil)
			t.Run("recipient_delete", func(t *testing.T) {
				wantTransferCanceled(t, v.site, v.owner, v.book, v.member, recipientDelete)
			})
			t.Run("recipient_revert", func(t *testing.T) {
				revertSentTransfer(t, v.site, v.owner, v.book, v.member, recipientUndo)
			})
			t.Run("third_delete", func(t *testing.T) {
				wantTransferCanceled(t, v.site, third, v.book, thirdID, thirdDelete)
			})
			t.Run("third_revert", func(t *testing.T) {
				revertSentTransfer(t, v.site, third, v.book, thirdID, thirdUndo)
			})
			rowsOf(t, v.call(t, v.owner, "getSettlement", v.book, "", 200).body, "transfers", 0)
			wantAttention(t, v.site, v.owner)
			t.Log("recipient and third member each canceled by DELETE and by group revert, no transfers or pending alerts remain")
		})
	}
}

func TestLedgerProxyCanUndoTheirWithdrawalOfAPendingTransfer(t *testing.T) {
	for _, state := range []string{"left", "removed"} {
		t.Run(state, func(t *testing.T) {
			v := visit(t)
			// Split the expense before the third member joins.
			v.call(t, v.owner, "createExpense", v.book, ledgerExpense, 201)
			from, third, thirdID := v.ledgerMembers(t)
			marked := v.call(t, v.peer, "markTransferSent", v.book, ledgerTransfer(from, v.member, 100), 201)
			id := textField(t, marked.body, "id")
			v.releaseLedgerPeer(t, from, third, state)
			revert := func(change reply) reply {
				t.Helper()
				undo := v.call(t, third, "revertChangeSet", v.book+"/"+change.header.Get("X-Change-Set"), "", 200)
				wantFields(t, rowsOf(t, undo.body, "results", 1)[0], object{"outcome": "reverted", "reason": nil})
				return undo
			}
			var canceled reply
			if state == "left" {
				canceled = v.call(t, third, "cancelTransfer", v.book+"/"+id, "", 204, "If-Match", `"1"`)
			} else {
				canceled = revert(marked)
			}
			suggestion := rowsOf(t, v.call(t, v.owner, "getSettlement", v.book, "", 200).body, "transfers", 1)[0]
			wantSuggestion(t, suggestion, from, v.member, 100)
			wantAttention(t, v.site, v.owner)
			revert(canceled)
			restored := rowsOf(t, v.call(t, v.owner, "getSettlement", v.book, "", 200).body, "transfers", 1)[0]
			wantFields(t, restored, object{
				"id": id, "version": 3, "status": "sent", "amount": marked.body["amount"],
				"from_member_id": from, "to_member_id": v.member, "updated_by_member_id": thirdID,
			})
			wantAttention(t, v.site, v.owner, transferAlert(v.book, id, thirdID))
			receipt := v.call(t, v.owner, "confirmTransfer", v.book+"/"+id, "", 200, "If-Match", `"3"`)
			wantFields(t, receipt.body, object{"status": "confirmed", "version": 4})
			wantTransferRevertSkipped(t, v.site, third, v.book, receipt, "update")
		})
	}
}

func TestLedgerPayerDepartureCannotReopenConfirmedTransfers(t *testing.T) {
	v := visit(t)
	from, third, _ := v.ledgerMembers(t)
	mark := v.call(t, v.peer, "markTransferSent", v.book, ledgerTransfer(from, v.member, 100), 201)
	path := v.book + "/" + textField(t, mark.body, "id")
	confirmed := v.call(t, v.owner, "confirmTransfer", path, "", 200, "If-Match", `"1"`)
	v.releaseLedgerPeer(t, from, third, "left")
	wantProblem(t, v.call(t, third, "cancelTransfer", path, "", 403, "If-Match", `"2"`), "forbidden", nil)
	wantTransferRevertSkipped(t, v.site, third, v.book, mark, "create")
	wantTransferRevertSkipped(t, v.site, third, v.book, confirmed, "update")
}

func TestLedgerUnpricedReceivedRefundPreventsOnlySharedSettlement(t *testing.T) {
	v := visit(t)
	check := func(settled bool, spent int) {
		t.Helper()
		for _, who := range []browser{v.owner, v.peer} {
			report := v.call(t, who, "listBalances", v.book, "", 200).body
			wantMoney(t, report, "my_net", "CNY", 0)
			wantFields(t, report, object{"settled": settled})
			wantFields(t, v.call(t, who, "getSettlement", v.book, "", 200).body, object{"settled": settled, "transfers": []any{}})
		}
		report := v.tool(t, "get_balances", object{"book_id": v.book}, "")
		wantFields(t, report, object{"settled": settled})
		wantMoney(t, report, "my_spent", "CNY", spent)
	}
	tr := ledgerRefund(v.member, 2200)
	in := object{
		"amount": tr["tax_included"], "charged": object{"amount": 9000, "currency": "CNY"}, "tax_refund": tr,
		"split": object{"mode": "subset", "parts": []object{{"member_id": v.member}}},
	}
	shared := v.call(t, v.owner, "createExpense", v.book, ledgerInput(t, in), 201)
	check(true, 9000) // An estimated refund has not changed the shared cost.
	tr["status"], tr["refunded"] = "refunded", object{"amount": 200, "currency": "JPY"}
	in["split"] = object{"mode": "personal", "parts": []object{}}
	v.call(t, v.owner, "createExpense", v.book, ledgerInput(t, in), 201)
	check(true, 18000) // A missing rate for a personal refund is private.
	path := v.book + "/" + textField(t, shared.body, "id")
	update := ledgerInput(t, object{"tax_refund": tr})
	saved := v.call(t, v.owner, "patchExpense", path, update, 200, "If-Match", `"1"`)
	wantMoney(t, saved.body, "effective", "CNY", 9000)
	check(false, 18000)
	rate := v.tool(t, "set_rate", object{"book_id": v.book, "currency": "JPY", "rate": "0.05"}, "")
	wantFields(t, rate, object{"version": 1, "rate": "0.05"})
	wantMoney(t, v.call(t, v.peer, "getExpense", path, "", 200).body, "effective", "CNY", 8000)
	check(true, 16000)
	t.Log("zero nets, personal refund excluded from settlement checks. Shared charge 9000 CNY minor units remained unsettled until the JPY rate reduced it to 8000")
}
