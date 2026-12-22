//go:build integration

package contract_test

import (
	"fmt"
	"testing"
	"time"
)

func openTrip(t *testing.T) (*site, browser, string) {
	t.Helper()
	s := devSite(t)
	a := s.login(t, "阿树")
	today := time.Now().UTC()
	body := fmt.Sprintf(`{"title":"示例之旅","start_date":%q,"end_date":%q,"timezone":"UTC","local_currency":"JPY","settle_currency":"CNY"}`,
		today.AddDate(0, 0, -2).Format(time.DateOnly), today.AddDate(0, 0, 10).Format(time.DateOnly))
	return s, a, textField(t, s.call(t, a, "createBook", "", body, 201).body, "id")
}

func TestOverdueUnclaimedBookingReachesClaimedPeers(t *testing.T) {
	s, a, id := openTrip(t)
	b, _ := itineraryPeer(t, s, a, id)
	guest := textField(t, s.call(t, a, "createMember", id, `{"name":"团团"}`, 201).body, "id")
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	body := fmt.Sprintf(`{"title":"星原","assignee_member_id":%q,"due_date":%q}`, guest, yesterday)
	booking := s.call(t, a, "createBooking", id, body, 201)
	for _, viewer := range []browser{a, b} {
		row := rowsOf(t, s.call(t, viewer, "listAttention", "?book_id="+id, "", 200).body, "items", 1)[0]
		wantFields(t, row, object{"kind": "booking_due", "date": yesterday, "overdue": true,
			"assignee_member_id": guest, "target": object{"type": "booking", "book_id": id, "id": booking.body["id"]}})
	}
}

func TestBookingReminderFollowsReassignmentAfterDepartureOrRemoval(t *testing.T) {
	for _, status := range []string{"left", "removed"} {
		t.Run(status, func(t *testing.T) {
			s, owner, id := openTrip(t)
			peer, third := s.login(t, "小禾"), s.login(t, "团团")
			invite := openInvite(t, s, owner, id)
			join := func(b browser) string {
				return textField(t, s.call(t, b, "acceptInvite", invite, "", 201).body, "member_id")
			}
			former, next := join(peer), join(third)
			due := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
			body := fmt.Sprintf(`{"title":"星原","assignee_member_id":%q,"due_date":%q}`, former, due)
			booking := textField(t, s.call(t, owner, "createBooking", id, body, 201).body, "id")
			path := id + "/" + booking
			row := object{"kind": "booking_due", "date": due, "overdue": true, "actor_member_id": nil, "subject": "星原",
				"target": object{"book_id": id, "type": "booking", "id": booking}}
			wantAttention(t, s, peer, row)
			wantAttention(t, s, third)
			if status == "left" {
				s.call(t, peer, "leaveBook", id, "", 200, "If-Match", `"1"`)
			} else {
				s.call(t, owner, "requestMemberRemoval", id+"/"+former, "", 200, "If-Match", `"1"`)
				s.call(t, third, "approveMemberRemoval", id+"/"+former, "", 200, "If-Match", `"2"`)
			}
			row["assignee_member_id"] = former
			wantAttention(t, s, peer)
			wantAttention(t, s, owner, row)
			wantAttention(t, s, third, row)
			patch := fmt.Sprintf(`{"assignee_member_id":%q}`, next)
			updated := s.call(t, third, "patchBooking", path, patch, 200, "If-Match", `"1"`)
			wantFields(t, updated.body, object{"assignee_member_id": next, "version": 2})
			delete(row, "assignee_member_id")
			wantAttention(t, s, owner)
			wantAttention(t, s, third, row)
			s.call(t, third, "markBookingBooked", path, "", 200, "If-Match", `"2"`)
			wantAttention(t, s, third)
		})
	}
}

func TestOffPageOperationBodiesAreNotRead(t *testing.T) {
	s, a, id, _ := newItinerary(t)
	first := s.call(t, a, "createBooking", id, itineraryBooking, 201)
	s.call(t, a, "createBooking", id, itineraryBooking, 201)
	// Fault injection in the isolated test schema. Reading the older
	// operation's field list would now fail. Keep metadata intact
	// so the older group still counts for pagination and visibility.
	_, err := s.pool.Exec(t.Context(), `UPDATE tp_operations SET fields='[1]' WHERE change_set_id=$1`, first.header.Get("X-Change-Set"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ op, ids string }{
		{"listAttention", ""}, {"listAttention", "?book_id=" + id}, {"listChanges", id + "?limit=1"}, {"listTrash", id},
	} {
		t.Run(tc.op, func(t *testing.T) {
			body := s.call(t, a, tc.op, tc.ids, "", 200).body
			if tc.op == "listChanges" {
				rowsOf(t, body, "items", 1)
				textField(t, body, "next_cursor")
			} else {
				rowsOf(t, body, "items", 0)
			}
		})
	}
}

func TestInTransitRefundSeparatesBelowThresholdAndPrivatePurchases(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, _ := itineraryPeer(t, s, a, id)
	add := func(n int, personal bool) {
		t.Helper()
		r := ledgerRefund(me, n)
		input := object{"amount": r["tax_included"], "tax_refund": r}
		if personal {
			input["split"] = object{"mode": "personal", "parts": []any{}}
		}
		s.call(t, a, "createExpense", id, ledgerInput(t, input), 201)
	}
	add(2200, false)
	check := func(viewer browser, sharedBelow, mine, missingShared, missingMine int) {
		t.Helper()
		for _, op := range []string{"listBalances", "listTaxRefunds"} {
			d := obj(t, s.call(t, viewer, op, id, "", 200).body["refund_summary"])
			shared, own := obj(t, d["shared"]), obj(t, d["mine"])
			wantMoney(t, shared, "in_transit", "CNY", 0)
			wantMoney(t, shared, "below_threshold", "CNY", sharedBelow)
			wantFields(t, shared, object{"missing_rate_count": missingShared, "unknown_threshold_count": 0})
			wantMoney(t, own, "in_transit", "CNY", mine)
			wantMoney(t, own, "below_threshold", "CNY", 0)
			wantFields(t, own, object{"missing_rate_count": missingMine, "unknown_threshold_count": 0})
		}
	}
	check(b, 0, 0, 1, 0)
	add(3300, true)
	check(b, 0, 0, 1, 0)
	check(a, 0, 0, 1, 2)
	s.call(t, a, "setRate", id+"/JPY", ledgerRate, 201)
	check(a, 1000, 2500, 0, 0)
	check(b, 1000, 0, 0, 0)
	wantMoney(t, s.call(t, b, "listBalances", id, "", 200).body, "pending_refunds", "CNY", 0)
}

func TestRecipientCanRecordDirectReceiptAndNotifyOnlyPayer(t *testing.T) {
	s, a, id, me := newItinerary(t)
	b, peer := itineraryPeer(t, s, a, id)
	s.call(t, b, "createExpense", id, ledgerExpense, 201)
	body := ledgerTransfer(me, peer, 100)
	created := s.call(t, b, "recordTransferReceived", id, body, 201, "Idempotency-Key", "direct")
	wantFields(t, created.body, object{"status": "confirmed", "version": 1, "updated_by_member_id": peer})
	wantReplay(t, created, s.call(t, b, "recordTransferReceived", id, body, 201, "Idempotency-Key", "direct"))
	wantFields(t, s.call(t, a, "getSettlement", id, "", 200).body, object{"settled": true, "transfers": []any{created.body}})
	receipt := transferAlert(id, textField(t, created.body, "id"), peer)
	receipt["kind"] = "transfer_received"
	wantAttention(t, s, a, receipt)
	wantAttention(t, s, b)
	wantTransferCanceled(t, s, b, id, peer, created)
	wantAttention(t, s, a)
}

func TestTransferReminderFollowsUnclaimDepartureAndRemoval(t *testing.T) {
	for _, status := range []string{"unclaimed", "left", "removed"} {
		t.Run(status, func(t *testing.T) {
			v := visit(t)
			recipient, third, _ := v.ledgerMembers(t)
			mark := v.call(t, v.owner, "markTransferSent", v.book, ledgerTransfer(v.member, recipient, 50), 201)
			transfer := textField(t, mark.body, "id")
			alert := transferAlert(v.book, transfer, v.member)
			wantAttention(t, v.site, v.peer, alert)
			wantAttention(t, v.site, v.owner)
			wantAttention(t, v.site, third)
			v.releaseLedgerPeer(t, recipient, third, status)
			alert["assignee_member_id"] = recipient
			wantAttention(t, v.site, v.owner, alert)
			wantAttention(t, v.site, third, alert)
			wantAttention(t, v.site, v.peer)
			wantProblem(t, v.call(t, v.peer, "listAttention", "?book_id="+v.book, "", 404), "not_found", nil)
			v.call(t, third, "confirmTransfer", v.book+"/"+transfer, "", 200, "If-Match", `"1"`)
			wantAttention(t, v.site, v.owner)
		})
	}
}

func TestMCPRefundSummaryAndVisibleActivityMatchWebAcrossPages(t *testing.T) {
	v := visit(t)
	v.call(t, v.owner, "setRate", v.book+"/JPY", ledgerRate, 201)
	purchase := func(payer browser, passport string, amount int, private bool) reply {
		t.Helper()
		tr := ledgerRefund(passport, amount)
		in := object{"tax_refund": tr, "amount": tr["tax_included"]}
		if private {
			in["split"] = object{"mode": "personal", "parts": []any{}}
		}
		return v.call(t, payer, "createExpense", v.book, ledgerInput(t, in), 201)
	}
	peer := obj(t, v.call(t, v.peer, "getBook", v.book, "", 200).body["book"])
	purchase(v.owner, v.member, 2200, false)
	purchase(v.owner, v.member, 3300, true)
	hidden := purchase(v.peer, textField(t, peer, "me"), 11000, true)
	report := v.call(t, v.owner, "listBalances", v.book, "", 200).body["refund_summary"]
	wantFields(t, v.tool(t, "get_balances", object{"book_id": v.book}, ""), object{"refund_summary": report})
	args := object{"book_id": v.book, "limit": 1}
	for i := range 2 {
		row := v.tool(t, "list_tax_refunds", args, "")
		wantFields(t, row, object{"refund_summary": report})
		if rowsOf(t, row, "items", 1)[0]["id"] == hidden.body["id"] {
			t.Fatal("another member's private purchase in refund page")
		}
		if i == 0 {
			args["cursor"] = textField(t, row, "next_cursor")
		} else {
			wantFields(t, row, object{"next_cursor": nil})
		}
	}
	latest := v.call(t, v.owner, "listChanges", v.book+"?limit=1", "", 200).body
	wantFields(t, v.tool(t, "get_activity", object{"book_id": v.book, "limit": 1}, ""), latest)
	v.tool(t, "get_activity", object{"book_id": v.book, "cursor": hidden.header.Get("X-Change-Set")}, "not_found")
	v.tool(t, "get_activity", object{"book_id": v.book, "change_set_id": hidden.header.Get("X-Change-Set")}, "not_found")
	// Corrupt only an invisible operation's field list, in the test schema.
	// The activity list must never decode it, even to choose the next cursor.
	tag, err := v.pool.Exec(t.Context(), `UPDATE tp_operations SET fields='[1]' WHERE change_set_id=$1`, hidden.header.Get("X-Change-Set"))
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatal("expected one private operation")
	}
	wantFields(t, v.tool(t, "get_activity", object{"book_id": v.book, "limit": 1}, ""), latest)
}
