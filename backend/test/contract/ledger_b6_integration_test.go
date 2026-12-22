//go:build integration

package contract_test

import (
	"strings"
	"testing"
)

func TestLedgerMissingSharedRatePreventsSettlementAndAllowsImmediateAIEdit(t *testing.T) {
	v := visit(t)
	scope := object{"book_id": v.book}
	check := func(settled bool, missing ...any) {
		t.Helper()
		want := object{"settled": settled}
		for _, viewer := range []browser{v.owner, v.peer} {
			report := v.call(t, viewer, "listBalances", v.book, "", 200).body
			wantFields(t, report, want)
			wantMoney(t, report, "my_net", "CNY", 0)
			wantFields(t, v.call(t, viewer, "getSettlement", v.book, "", 200).body, object{"settled": settled, "transfers": []any{}})
		}
		wantFields(t, v.tool(t, "get_balances", scope, ""), object{"settled": settled, "missing": missing})
	}
	private := v.call(t, v.owner, "createExpense", v.book, personalExpense, 201)
	wantFields(t, private.body, object{"effective": nil})
	check(false, "USD")
	// One participant paid the whole shared cost. All nets stay zero throughout.
	shared := object{
		"amount": object{"amount": 200, "currency": "CNY"},
		"split":  object{"mode": "subset", "parts": []object{{"member_id": v.member}}},
	}
	v.call(t, v.owner, "createExpense", v.book, ledgerInput(t, shared), 201)
	check(true, "USD")
	shared["amount"] = object{"amount": 200, "currency": "JPY"}
	unpriced := v.call(t, v.owner, "createExpense", v.book, ledgerInput(t, shared), 201)
	wantFields(t, unpriced.body, object{"effective": nil})
	check(false, "JPY", "USD")
	rate := v.tool(t, "set_rate", object{"book_id": v.book, "currency": "JPY", "rate": "0.05"}, "")
	wantFields(t, rate, object{"version": 1, "rate": "0.05"})
	check(true, "USD")
	edit := object{"book_id": v.book, "expense_id": private.body["id"], "version": 1, "description": "雾川"}
	wantFields(t, v.tool(t, "update_expense", edit, ""), object{"version": 2, "effective": nil})
	edit["expense_id"] = unpriced.body["id"]
	group := v.held(t, "update_expense", edit)
	wantFields(t, v.call(t, v.owner, "getChangeSet", v.book+"/"+group, "", 200).body, object{"status": "held", "op_count": 1})
	path := v.book + "/" + textField(t, unpriced.body, "id")
	wantFields(t, v.call(t, v.peer, "getExpense", path, "", 200).body, object{"version": 1, "description": nil})
	t.Log("web balances, settlement and SDK agree at zero net. Missing shared rate blocked settlement, missing personal rate did not. AI rate and private edit applied, settled shared edit held")
}

func TestLedgerSDKExistingRateRequiresCurrentVersion(t *testing.T) {
	v := visit(t)
	created := v.call(t, v.peer, "setRate", v.book+"/JPY", ledgerRate, 201)
	args := object{"book_id": v.book, "currency": "JPY", "rate": "0.04"}
	conflict := v.tool(t, "set_rate", args, "version_conflict")
	wantProblem(t, reply{body: conflict}, "version_conflict", object{"current": created.body})
	args["version"] = 1
	saved := v.tool(t, "set_rate", args, "")
	wantFields(t, saved, object{"version": 2, "rate": "0.04", "currency": "JPY", "updated_by_member_id": v.member})
	current := rowsOf(t, v.call(t, v.peer, "listRates", v.book, "", 200).body, "rates", 1)[0]
	wantFields(t, saved, current)
	stale := v.tool(t, "set_rate", args, "version_conflict")
	wantProblem(t, reply{body: stale}, "version_conflict", object{"current": current})
	t.Log("SDK set_rate returned version_conflict with exact current for omitted and stale versions, current version updated successfully")
}

func (v *sdkVisit) ledgerMembers(t *testing.T) (string, browser, string) {
	t.Helper()
	book := obj(t, v.call(t, v.peer, "getBook", v.book, "", 200).body["book"])
	invite := v.call(t, v.owner, "getInvite", v.book, "", 200)
	token, ok := strings.CutPrefix(textField(t, invite.body, "url"), v.local.URL+"/join/")
	if !ok || token == "" || strings.ContainsAny(token, "/?#") {
		t.Fatal("unexpected local invitation URL")
	}
	third := v.login(t, "团团")
	joined := v.call(t, third, "acceptInvite", token, "", 201)
	return textField(t, book, "me"), third, textField(t, joined.body, "member_id")
}

func (v *sdkVisit) releaseLedgerPeer(t *testing.T, peer string, third browser, state string) {
	t.Helper()
	path := v.book + "/" + peer
	switch state {
	case "unclaimed":
		updated := v.call(t, v.peer, "unclaimMember", path, "", 200, "If-Match", `"1"`)
		wantFields(t, updated.body, object{"status": "active", "claimed": false})
	case "left":
		updated := v.call(t, v.peer, "leaveBook", v.book, "", 200, "If-Match", `"1"`)
		wantFields(t, updated.body, object{"status": "left"})
	case "removed":
		pending := v.call(t, v.owner, "requestMemberRemoval", path, "", 200, "If-Match", `"1"`)
		wantFields(t, pending.body, object{"status": "active", "version": 2})
		updated := v.call(t, third, "approveMemberRemoval", path, "", 200, "If-Match", `"2"`)
		wantFields(t, updated.body, object{"status": "removed", "version": 3})
	}
	wantProblem(t, v.call(t, v.peer, "getSettlement", v.book, "", 404), "not_found", nil)
}

func (v *sdkVisit) rejectImmediateAIMarks(t *testing.T, peer string) {
	t.Helper()
	before := v.call(t, v.owner, "listChanges", v.book, "", 200).body
	settlement := v.call(t, v.owner, "getSettlement", v.book, "", 200).body
	amount := object{"amount": 100, "currency": "CNY"}
	t.Run("bearer", func(t *testing.T) {
		input := ledgerTransfer(v.member, peer, 100)
		for _, session := range []browser{{}, v.owner} {
			wantProblem(t, v.call(t, session, "markTransferSent", v.book, input, 403, v.bearer()...), "human_only", nil)
		}
		t.Log("Bearer with and without web cookie returned 403 human_only")
	})
	t.Run("single", func(t *testing.T) {
		args := object{"book_id": v.book, "to_member_id": peer, "amount": amount}
		wantProblem(t, reply{body: v.tool(t, "mark_transfer_sent", args, "human_only")}, "human_only", nil)
		t.Log("SDK mark_transfer_sent returned human_only")
	})
	t.Run("batch", func(t *testing.T) {
		args := object{"book_id": v.book, "ops": []object{
			{"tool": "add_expense", "arguments": object{"amount": amount}},
			{"tool": "mark_transfer_sent", "arguments": object{"to_member_id": peer, "amount": amount}},
		}}
		wantProblem(t, reply{body: v.tool(t, "apply_changes", args, "human_only")}, "human_only", object{"op_index": float64(1)})
		rowsOf(t, v.call(t, v.owner, "listExpenses", v.book, "", 200).body, "items", 0)
		t.Log("SDK apply_changes returned human_only at op_index=1 and rolled back the earlier expense")
	})
	wantFields(t, v.call(t, v.owner, "listChanges", v.book, "", 200).body, before)
	wantFields(t, v.call(t, v.owner, "getSettlement", v.book, "", 200).body, settlement)
}

func TestLedgerMemberStatusControlsTransferRights(t *testing.T) {
	for _, state := range []string{"unclaimed", "left", "removed"} {
		t.Run(state, func(t *testing.T) {
			v := visit(t)
			peer, third, thirdID := v.ledgerMembers(t)
			proxy := ledgerTransfer(peer, v.member, 100)
			wantProblem(t, v.call(t, third, "markTransferSent", v.book, proxy, 403), "forbidden", nil)
			args := object{"book_id": v.book, "to_member_id": peer, "amount": object{"amount": 100, "currency": "CNY"}}
			sent := v.tool(t, "mark_transfer_sent", args, "")
			wantFields(t, sent, object{"status": "sent", "version": 1, "from_member_id": v.member, "to_member_id": peer})
			path := v.book + "/" + textField(t, sent, "id")
			wantProblem(t, v.call(t, third, "confirmTransfer", path, "", 403, "If-Match", `"1"`), "forbidden", nil)
			v.releaseLedgerPeer(t, peer, third, state)
			t.Run("existing_sent", func(t *testing.T) {
				headers := append(v.bearer(), "If-Match", `"1"`)
				wantProblem(t, v.call(t, browser{}, "confirmTransfer", path, "", 403, headers...), "human_only", nil)
				wantProblem(t, v.call(t, v.peer, "confirmTransfer", path, "", 404, "If-Match", `"1"`), "not_found", nil)
				confirmed := v.call(t, third, "confirmTransfer", path, "", 200, "If-Match", `"1"`)
				wantFields(t, confirmed.body, object{"status": "confirmed", "version": 2, "updated_by_member_id": thirdID})
				wantRule(t, v.call(t, v.owner, "cancelTransfer", path, "", 422, "If-Match", `"2"`), "already_confirmed")
				t.Log("existing sent confirmed by an active third member, former account and AI denied, two-step receipt remained final")
			})
			t.Run("proxy_payer", func(t *testing.T) {
				mark := v.call(t, third, "markTransferSent", v.book, proxy, 201)
				wantFields(t, mark.body, object{"status": "sent", "from_member_id": peer, "to_member_id": v.member, "updated_by_member_id": thirdID})
				wantTransferCanceled(t, v.site, third, v.book, thirdID, mark)
				t.Log("active third member marked for absent payer and canceled through a new change set")
			})
			t.Run("web_recipient", func(t *testing.T) {
				mark := v.call(t, v.owner, "markTransferSent", v.book, ledgerTransfer(v.member, peer, 100), 201)
				wantFields(t, mark.body, object{"status": "confirmed", "version": 1, "from_member_id": v.member, "to_member_id": peer})
				key := v.book + "/" + textField(t, mark.body, "id")
				wantProblem(t, v.call(t, third, "cancelTransfer", key, "", 403, "If-Match", `"1"`), "forbidden", nil)
				wantProblem(t, v.call(t, browser{}, "cancelTransfer", key, "", 403, append(v.bearer(), "If-Match", `"1"`)...), "human_only", nil)
				wantTransferCanceled(t, v.site, v.owner, v.book, v.member, mark)
				t.Log("web mark confirmed at version 1, only marker could cancel through a new change set")
			})
			v.rejectImmediateAIMarks(t, peer)
		})
	}
}

func TestLedgerMarkerRightsFollowAccountWhenNameIsReassigned(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	token := openInvite(t, s, b, id)
	guest := textField(t, s.call(t, b, "createMember", id, `{"name":"团团"}`, 201).body, "id")
	immediate := s.call(t, a, "markTransferSent", id, ledgerTransfer(me, guest, 100), 201)
	proxy := s.call(t, a, "markTransferSent", id, ledgerTransfer(guest, peer, 100), 201)
	wantFields(t, immediate.body, object{"status": "confirmed", "updated_by_member_id": me})
	wantFields(t, proxy.body, object{"status": "sent", "updated_by_member_id": me})
	s.call(t, a, "unclaimMember", id+"/"+me, "", 200, "If-Match", `"1"`)
	other := s.login(t, "团团")
	s.call(t, other, "acceptInvite", token, ledgerInput(t, object{"member_id": me}), 200)
	for _, mark := range []reply{immediate, proxy} {
		path := id + "/" + textField(t, mark.body, "id")
		wantProblem(t, s.call(t, a, "cancelTransfer", path, "", 404, "If-Match", `"1"`), "not_found", nil)
		for _, version := range []string{`"1"`, `"2"`} {
			wantProblem(t, s.call(t, other, "cancelTransfer", path, "", 403, "If-Match", version), "forbidden", nil)
		}
		undo := s.call(t, other, "revertChangeSet", id+"/"+mark.header.Get("X-Change-Set"), "", 200)
		wantFields(t, undo.body, object{"change_set": nil})
		wantFields(t, rowsOf(t, undo.body, "results", 1)[0], object{"outcome": "skipped", "reason": "changed_since"})
	}
	rejoined := s.call(t, a, "acceptInvite", token, "", 201)
	member := textField(t, rejoined.body, "member_id")
	if member == me || member == guest {
		t.Fatal("expected the original marker to rejoin under a different member id")
	}
	wantTransferCanceled(t, s, a, id, member, immediate)
	wantTransferCanceled(t, s, a, id, member, proxy)
	rowsOf(t, s.call(t, b, "getSettlement", id, "", 200).body, "transfers", 0)
	t.Log("claiming the marker's member ID granted no cancellation or undo rights. Original account rejoined under a new name and canceled both marks")
}

func TestLedgerClaimedPayerCanCancelSentButOnlyMarkerCanCancelOneStep(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	payer := textField(t, s.call(t, a, "createMember", id, `{"name":"团团"}`, 201).body, "id")
	recipient := textField(t, s.call(t, a, "createMember", id, `{"name":"星原"}`, 201).body, "id")
	mark := func(to string, amount int) reply {
		t.Helper()
		return s.call(t, a, "markTransferSent", id, ledgerTransfer(payer, to, amount), 201)
	}
	first, second, immediate := mark(peer, 100), mark(peer, 101), mark(recipient, 100)
	wantFields(t, first.body, object{"status": "sent"})
	wantFields(t, second.body, object{"status": "sent"})
	wantFields(t, immediate.body, object{"status": "confirmed"})
	claimant := s.login(t, "团团")
	s.call(t, claimant, "acceptInvite", openInvite(t, s, a, id), ledgerInput(t, object{"member_id": payer}), 200)
	wantTransferCanceled(t, s, claimant, id, payer, first)
	wantTransferCanceled(t, s, a, id, me, second)
	for _, who := range []browser{claimant, b} {
		key := id + "/" + textField(t, immediate.body, "id")
		wantProblem(t, s.call(t, who, "cancelTransfer", key, "", 403, "If-Match", `"1"`), "forbidden", nil)
	}
	wantTransferCanceled(t, s, a, id, me, immediate)
	rowsOf(t, s.call(t, b, "getSettlement", id, "", 200).body, "transfers", 0)
	t.Log("after payer claimed the name, payer and marker could each cancel sent, only marker could cancel one-step confirmation")
}

func TestLedgerAITransferRequiresClaimedRecipientEvenWhenHeld(t *testing.T) {
	v := visit(t)
	peer := textField(t, obj(t, v.call(t, v.peer, "getBook", v.book, "", 200).body["book"]), "me")
	input := ledgerTransfer(v.member, peer, 100)
	rest := v.call(t, browser{}, "markTransferSent", v.book, input, 201, v.bearer()...)
	want := object{"status": "sent", "version": 1, "from_member_id": v.member, "to_member_id": peer}
	wantFields(t, rest.body, want)
	amount := object{"amount": 101, "currency": "CNY"}
	batch := object{"book_id": v.book, "ops": []object{
		{"tool": "mark_transfer_sent", "arguments": object{"to_member_id": peer, "amount": amount}},
	}}
	result := v.tool(t, "apply_changes", batch, "")
	wantFields(t, rowsOf(t, result, "results", 1)[0], want)
	v.holdEdits(t)
	args := object{"book_id": v.book, "to_member_id": peer, "amount": object{"amount": 102, "currency": "CNY"}}
	group := v.held(t, "mark_transfer_sent", args)
	path := v.book + "/" + group
	pending := rowsOf(t, v.call(t, v.owner, "getChangeSet", path, "", 200).body, "ops", 1)[0]
	v.call(t, v.peer, "leaveBook", v.book, "", 200, "If-Match", `"1"`)
	before := v.call(t, v.owner, "getSettlement", v.book, "", 200).body
	wantProblem(t, v.call(t, browser{}, "markTransferSent", v.book, input, 403, v.bearer()...), "human_only", nil)
	v.tool(t, "mark_transfer_sent", args, "human_only")
	v.tool(t, "apply_changes", batch, "human_only")
	decision := v.call(t, v.owner, "confirmChangeSet", path, "", 200).body
	wantFields(t, decision, object{"status": "discarded"})
	wantFields(t, rowsOf(t, decision, "skipped", 1)[0], object{"op_id": pending["id"], "outcome": "skipped", "reason": "changed_since"})
	wantFields(t, v.call(t, v.owner, "getSettlement", v.book, "", 200).body, before)
	t.Log("active recipient allowed Bearer and SDK batch sent, departure blocked new AI marks and approval skipped the earlier proposal")
}

func TestLedgerImmediateConfirmationKeepsOriginalMarkThroughUndoAndRedo(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, id)
	guest := textField(t, s.call(t, a, "createMember", id, `{"name":"团团"}`, 201).body, "id")
	mark := s.call(t, a, "markTransferSent", id, ledgerTransfer(me, guest, 100), 201)
	key := textField(t, mark.body, "id")
	undo := func(change reply, action string) reply {
		t.Helper()
		reverse := s.call(t, a, "revertChangeSet", id+"/"+change.header.Get("X-Change-Set"), "", 200)
		wantFields(t, rowsOf(t, reverse.body, "results", 1)[0], object{"outcome": "reverted", "reason": nil})
		group := obj(t, reverse.body["change_set"])
		wantFields(t, group, object{"status": "applied", "id": reverse.header.Get("X-Change-Set")})
		wantFields(t, rowsOf(t, group, "ops", 1)[0], object{"action": action, "entity": "transfer", "entity_id": key})
		return reverse
	}
	removed := undo(mark, "delete")
	rowsOf(t, s.call(t, b, "getSettlement", id, "", 200).body, "transfers", 0)
	undo(removed, "create")
	got := rowsOf(t, s.call(t, b, "getSettlement", id, "", 200).body, "transfers", 2)
	wantFields(t, got[1], object{"id": key, "version": 3, "status": "confirmed", "amount": mark.body["amount"]})
	wantProblem(t, s.call(t, b, "cancelTransfer", id+"/"+key, "", 403, "If-Match", `"3"`), "forbidden", nil)
	cancel := s.call(t, a, "cancelTransfer", id+"/"+key, "", 204, "If-Match", `"3"`)
	wantFields(t, rowsOf(t, itineraryChange(t, s, b, id, cancel), "ops", 1)[0], object{"entity_id": key, "action": "delete"})
	rowsOf(t, s.call(t, b, "getSettlement", id, "", 200).body, "transfers", 0)
	t.Log("undo and redo retained the one-step receipt at version 3, only the original marker could cancel")
}
