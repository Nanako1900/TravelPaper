package catalog_test

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/mcp/catalog"
)

func TestOpenBookRequiresGrantAndLibraryPaginatesOnlyVisibleBooks(t *testing.T) {
	f := newTrip()
	input := bookInput()
	input["member_names"] = []string{"团团"}
	f.refused(t, f.me, "create_book", input, core.Forbidden)
	f.me.Connection.CanCreateBooks = true
	book := f.ok(t, "create_book", input, 201)
	newID := book.String("id")
	if !core.ValidID(newID) || newID == f.BookID || book["title"] != "示例之旅" || f.Delta.GrantConnection != f.me.AIConnectionID {
		t.Fatalf("book not opened for this connection %#v", book)
	}
	number(t, book, "version", 1)
	rows(t, f.ok(t, "list_books", nil, 200), "items", 1)
	f.me.Connection.BookIDs = append(f.me.Connection.BookIDs, newID)
	firstPage := f.ok(t, "list_books", core.Data{"limit": 1}, 200)
	firstBook := rows(t, firstPage, "items", 1)[0]
	last := f.ok(t, "list_books", core.Data{"cursor": firstPage["next_cursor"]}, 200)
	lastBook := rows(t, last, "items", 1)[0]
	if firstBook["id"] != firstPage["next_cursor"] || firstBook["id"] == lastBook["id"] || last["next_cursor"] != nil {
		t.Fatal("invalid library pagination")
	}
	overview := f.ok(t, "get_book", core.Data{"book_id": newID}, 200)
	people := rows(t, overview, "members", 2)
	if core.Object(overview["book"])["me"] != people[0]["id"] || people[0]["name"] != "阿树" || people[1]["name"] != "团团" || people[1]["claimed"] != false {
		t.Fatalf("incorrect creator and companion %#v", overview)
	}
	rows(t, overview, "days", 2)
}

func TestGetRulesReturnsDatedPublishedData(t *testing.T) {
	f := newTrip()
	rules := f.ok(t, "get_rules", core.Data{"country": "jp"}, 200)
	if rules["country"] != "jp" || rules["verified_at"] == nil || rules["sources"] == nil || rules["tax_refund"] == nil {
		t.Fatal(rules)
	}
	f.refused(t, f.me, "get_rules", core.Data{"country": "zz"}, core.NotFound)
}

func TestItineraryWritesDayRoutesAndVisibleChanges(t *testing.T) {
	f := newTrip()
	day := f.ok(t, "set_day", core.Data{"date": first, "version": 0, "city": "雾川"}, 200)
	number(t, day, "version", 1)
	add := f.call(t, f.me, "add_item", addItem(), 201)
	item := body(add).String("id")
	edit := core.Data{"item_id": item, "version": 1, "note": "星原"}
	updated := f.ok(t, "update_item", edit, 200)
	number(t, updated, "version", 2)
	if updated["note"] != "星原" {
		t.Fatal(updated)
	}
	conflict := f.refused(t, f.me, "update_item", edit, core.VersionConflict)
	if !reflect.DeepEqual(core.Clone[any](conflict.Current), map[string]any(updated)) {
		t.Fatal("conflict lacks latest projected item")
	}
	placed := f.ok(t, "set_place", core.Data{"item_id": item, "version": 2, "name": "雾川", "address": "星原"}, 200)
	number(t, placed, "version", 3)
	if place := core.Object(placed["place"]); place["address"] != "星原" || place["name"] != "雾川" || place["maps_url"] == nil {
		t.Fatal(placed)
	}
	legArgs := core.Data{"date": first, "to_item_id": item, "mode": "walk", "minutes": 20}
	leg := f.ok(t, "set_leg", legArgs, 201)
	if leg["from_item_id"] != nil || leg["to_item_id"] != item {
		t.Fatal(leg)
	}
	if problem := f.refused(t, f.me, "set_leg", legArgs, core.InvalidRequest); !slices.Equal(problem.Fields, []string{"version"}) {
		t.Fatalf("version missing %#v", problem)
	}
	legArgs["minutes"], legArgs["version"], legArgs["leg_id"] = 10, 1, leg["id"]
	number(t, f.ok(t, "set_leg", legArgs, 200), "version", 2)
	visible := body(f.call(t, f.peer, "get_day", core.Data{"date": first}, 200))
	if core.Object(visible["day"])["city"] != "雾川" || rows(t, visible, "items", 1)[0]["id"] != item {
		t.Fatal(visible)
	}
	number(t, rows(t, visible, "legs", 1)[0], "minutes", 10)
	if len(f.Image.Groups) != 1 || len(f.Image.Groups[add.GroupID].Ops) != 6 {
		t.Fatal("related edits not grouped")
	}
}

func TestMoveAndDeleteReturnCheckedVersion(t *testing.T) {
	f := newTrip()
	a := f.ok(t, "add_item", addItem(), 201)
	b := f.ok(t, "add_item", core.Data{"title": "星原", "date": second}, 201)
	move := core.Data{"item_id": a["id"], "version": 1, "date": second, "after_item_id": b["id"]}
	moved := f.ok(t, "move_item", move, 200)
	number(t, moved, "version", 2)
	items := rows(t, f.ok(t, "get_day", core.Data{"date": second}, 200), "items", 2)
	if moved["date"] != second || items[0]["id"] != b["id"] || items[1]["id"] != a["id"] {
		t.Fatal(items)
	}
	del := core.Data{"item_id": a["id"], "version": 1}
	f.refused(t, f.me, "remove_item", del, core.VersionConflict)
	del["version"] = 2
	deleted := f.ok(t, "remove_item", del, 204)
	number(t, deleted, "version", 3)
	if deleted["id"] != a["id"] || !deleted.Bool("deleted") || len(f.Image.Trash) != 1 {
		t.Fatal(deleted)
	}
	rows(t, f.ok(t, "get_day", core.Data{"date": second}, 200), "items", 1)
}

func TestBookingUpdateStatusAndFilteredCursor(t *testing.T) {
	f := newTrip()
	firstBooking := f.ok(t, "upsert_booking", core.Data{"title": "星原", "due_date": first}, 201)
	f.ok(t, "upsert_booking", core.Data{"title": "雾川", "due_date": second}, 201)
	page := f.ok(t, "list_bookings", core.Data{"status": "todo", "limit": 1}, 200)
	if rows(t, page, "items", 1)[0]["id"] != firstBooking["id"] || page["next_cursor"] != firstBooking["id"] {
		t.Fatal(page)
	}
	next := f.ok(t, "list_bookings", core.Data{"status": "todo", "cursor": page["next_cursor"]}, 200)
	if rows(t, next, "items", 1)[0]["title"] != "雾川" || next["next_cursor"] != nil {
		t.Fatal(next)
	}
	patch := core.Data{"booking_id": firstBooking["id"], "version": 1, "paid": cost(250), "status": "booked", "free_cancel_until": first}
	updated := f.ok(t, "upsert_booking", patch, 200)
	number(t, updated, "version", 2)
	number(t, core.Object(updated["paid"]), "amount", 250)
	if updated["title"] != "星原" || updated["free_cancel_until"] != first {
		t.Fatal(updated)
	}
	only := f.ok(t, "list_bookings", core.Data{"status": "booked"}, 200)
	if rows(t, only, "items", 1)[0]["id"] != firstBooking["id"] {
		t.Fatal(only)
	}
	f.refused(t, f.me, "list_bookings", core.Data{"status": "todo", "cursor": firstBooking["id"]}, core.InvalidRequest)
	f.refused(t, f.me, "upsert_booking", patch, core.VersionConflict)
}

func refund(member string) core.Data {
	return core.Data{"passport_member_id": member, "status": "pending_customs", "store": "雾川", "purchase_date": first, "tax_rate": "0.10", "tax_included": cost(1100)}
}

func TestExpensesRefundProjectionFiltersAndRemoval(t *testing.T) {
	f := newTrip()
	d := f.ok(t, "add_expense", core.Data{"amount": cost(1100)}, 201)
	expense := d.String("id")
	number(t, d, "version", 1)
	if d["date"] != first || rows(t, d, "payers", 1)[0]["member_id"] != f.Actor.MemberID {
		t.Fatal(d)
	}
	f.ok(t, "add_expense", core.Data{"amount": cost(100)}, 201)
	edit := core.Data{"expense_id": expense, "version": 1, "category": "shop", "description": "星原"}
	number(t, f.ok(t, "update_expense", edit, 200), "version", 2)
	tr := refund(f.me.MemberID)
	tr["expense_id"], tr["version"] = expense, 2
	taxed := f.ok(t, "set_tax_refund", tr, 200)
	number(t, taxed, "version", 3)
	tax := core.Object(taxed["tax_refund"])
	number(t, core.Object(tax["estimated_refund"]), "amount", 100)
	filter := core.Data{"date": first, "category": "shop", "member_id": f.peer.MemberID, "tax_refund": "pending_customs"}
	if rows(t, f.ok(t, "list_expenses", filter, 200), "items", 1)[0]["id"] != expense {
		t.Fatal("filtered expenses mismatch")
	}
	next := core.Data{"expense_id": expense, "version": 3, "tax_refund": core.Data{"status": "customs_confirmed"}}
	number(t, f.ok(t, "set_tax_refund", next, 200), "version", 4)
	rows(t, f.ok(t, "list_expenses", filter, 200), "items", 0)
	list := f.ok(t, "list_tax_refunds", nil, 200)
	if rows(t, list, "items", 1)[0]["id"] != expense || list["rules"] != "jp" || list["departure_date"] != second {
		t.Fatal(list)
	}
	number(t, core.Object(core.Object(list["totals"])["customs_confirmed"]), "amount", 100)
	del := f.ok(t, "remove_expense", core.Data{"expense_id": expense, "version": 4}, 204)
	number(t, del, "version", 5)
	if del["id"] != expense || !del.Bool("deleted") {
		t.Fatal(del)
	}
	rows(t, f.ok(t, "list_tax_refunds", nil, 200), "items", 0)
}

func TestBalancesRatesAndOnlyTheConnectedPayer(t *testing.T) {
	f := newTrip()
	rate := core.Data{"currency": "CNY", "rate": "20.0005"}
	number(t, f.ok(t, "set_rate", rate, 201), "version", 1)
	problem := f.refused(t, f.me, "set_rate", rate, core.VersionConflict)
	current := core.Object(problem.Current)
	number(t, current, "version", 1)
	if current["rate"] != "20.0005" || current["currency"] != "CNY" || current["updated_by_member_id"] != f.Actor.MemberID {
		t.Fatal("missing the current published rate on a first-write conflict")
	}
	rate["rate"], rate["version"] = "20.05", 1
	number(t, f.ok(t, "set_rate", rate, 200), "version", 2)
	f.refused(t, f.me, "set_rate", rate, core.VersionConflict)
	f.call(t, f.peer, "add_expense", core.Data{"amount": cost(200)}, 201)
	report := f.ok(t, "get_balances", nil, 200)
	rows(t, report, "balances", 2)
	number(t, core.Object(report["my_net"]), "amount", -100)
	number(t, rows(t, report, "rates", 1)[0], "version", 2)
	suggestion := rows(t, report, "transfers", 1)[0]
	if report["suggested_payer_member_id"] != f.me.MemberID || suggestion["from_member_id"] != f.me.MemberID || suggestion["to_member_id"] != f.peer.MemberID || suggestion["status"] != "suggested" {
		t.Fatal(report)
	}
	send := core.Data{"to_member_id": f.peer.MemberID, "amount": cost(100), "from_member_id": f.peer.MemberID}
	f.refused(t, f.me, "mark_transfer_sent", send, core.InvalidRequest)
	delete(send, "from_member_id")
	f.me.MemberID = f.peer.MemberID
	marked := f.ok(t, "mark_transfer_sent", send, 201)
	if marked["from_member_id"] != f.Actor.MemberID || marked["to_member_id"] != f.peer.MemberID || marked["status"] != "sent" {
		t.Fatal(marked)
	}
	number(t, marked, "version", 1)
	if rows(t, f.ok(t, "get_balances", nil, 200), "transfers", 1)[0]["id"] != marked["id"] {
		t.Fatal("transfer missing")
	}
}

func TestMCPRejectsOneStepTransferIncludingHeldAndBatchWrites(t *testing.T) {
	for _, state := range []string{"unclaimed", "left", "removed"} {
		for _, hold := range []bool{false, true} {
			f := newTrip()
			f.me.Connection.HoldChanges = hold
			k := core.Key{Kind: "member", ID: f.peer.MemberID}
			if state == "unclaimed" {
				f.Image.Records[k].Data["_user_id"] = nil
			} else {
				f.Image.Records[k].Data["status"] = state
			}
			send := core.Data{"to_member_id": k.ID, "amount": cost(100)}
			f.refused(t, f.me, "mark_transfer_sent", send, core.HumanOnly)
			f.refused(t, f.me, "apply_changes", ops(op("add_item", addItem()), op("mark_transfer_sent", send)), core.HumanOnly)
			if len(f.Image.Groups) != 0 || len(f.Image.Snapshots) != 0 || len(f.Image.Records) != 3 {
				t.Errorf("failed batch wrote a partial change for %s, hold=%v", state, hold)
			}
		}
	}
}

func TestPagesAndOwnJournalsRespectVersions(t *testing.T) {
	f := newTrip()
	p := f.ok(t, "upsert_page", core.Data{"title": "雾川", "body_md": "星原", "sort": "2", "pinned_date": first}, 201)
	f.ok(t, "upsert_page", core.Data{"title": "星原", "body_md": "", "kind": "original", "sort": "1"}, 201)
	patch := core.Data{"page_id": p["id"], "version": 1, "body_md": "雾川", "pinned_date": nil}
	number(t, f.ok(t, "upsert_page", patch, 200), "version", 2)
	f.refused(t, f.me, "upsert_page", patch, core.VersionConflict)
	entry := f.ok(t, "get_page", core.Data{"page_id": p["id"]}, 200)
	if entry["body_md"] != "雾川" || entry["pinned_date"] != nil || entry["title"] != "雾川" {
		t.Fatal(entry)
	}
	list := rows(t, f.ok(t, "list_pages", nil, 200), "items", 2)
	if _, full := list[1]["body_md"]; full || list[1]["id"] != p["id"] || list[0]["kind"] != "original" {
		t.Fatal(list)
	}
	journal := core.Data{"date": first, "body_md": "星原"}
	firstEntry := f.ok(t, "write_journal", journal, 201)
	if firstEntry["member_id"] != f.me.MemberID {
		t.Fatal(firstEntry)
	}
	f.refused(t, f.me, "write_journal", journal, core.InvalidRequest)
	f.call(t, f.peer, "write_journal", journal, 201)
	journal["body_md"], journal["version"] = "雾川", 1
	number(t, f.ok(t, "write_journal", journal, 200), "version", 2)
	f.refused(t, f.me, "write_journal", journal, core.VersionConflict)
	day := f.ok(t, "get_day", core.Data{"date": first}, 200)
	entries := rows(t, day, "journals", 2)
	if entries[0]["member_id"] != f.me.MemberID || entries[0]["body_md"] != "雾川" || entries[1]["member_id"] != f.peer.MemberID || entries[1]["body_md"] != "星原" {
		t.Fatal(entries)
	}
}

func TestSearchVisibleTextAndStableUnicodeExcerpts(t *testing.T) {
	f := newTrip()
	item := addItem()
	item["links"] = []core.Data{{"label": "星原", "url": "https://example.invalid/hidden"}}
	f.ok(t, "add_item", item, 201)
	f.ok(t, "upsert_page", core.Data{"title": "雾川", "body_md": strings.Repeat("雾", 80) + "K星原" + strings.Repeat("川", 80)}, 201)
	firstPage := f.ok(t, "search", core.Data{"query": "星原", "limit": 1}, 200)
	if rows(t, firstPage, "items", 1)[0]["field"] != "links.label" || firstPage["next_cursor"] == nil {
		t.Fatal(firstPage)
	}
	last := f.ok(t, "search", core.Data{"query": "星原", "cursor": firstPage["next_cursor"]}, 200)
	match := rows(t, last, "items", 1)[0]
	if match["field"] != "body_md" || match["excerpt"] != strings.Repeat("雾", 39)+"K星原"+strings.Repeat("川", 40) || last["next_cursor"] != nil {
		t.Fatal(match)
	}
	for _, query := range []string{f.me.UserID, f.me.MemberID, "hidden", "active", "original"} {
		rows(t, f.ok(t, "search", core.Data{"query": query}, 200), "items", 0)
	}
	f.refused(t, f.me, "search", core.Data{"query": "星原", "cursor": f.me.MemberID}, core.InvalidRequest)
}

func TestPersonalDataHiddenAcrossListsActivitySearchAndWrites(t *testing.T) {
	f := newTrip()
	input := core.Data{"amount": cost(1100), "description": "星原", "split": core.Data{"mode": "personal", "parts": []any{}}, "tax_refund": refund(f.me.MemberID)}
	private := f.call(t, f.me, "add_expense", input, 201)
	expense := body(private).String("id")
	for _, name := range []string{"list_expenses", "list_tax_refunds", "get_activity", "list_snapshots", "search"} {
		var args core.Data
		if name == "search" {
			args = core.Data{"query": "星原"}
		}
		rows(t, f.ok(t, name, args, 200), "items", 1)
		peer := body(f.call(t, f.peer, name, args, 200))
		rows(t, peer, "items", 0)
		if peer["next_cursor"] != nil {
			t.Fatal("private cursor")
		}
	}
	f.refused(t, f.peer, "get_activity", core.Data{"change_set_id": private.GroupID}, core.NotFound)
	f.refused(t, f.peer, "update_expense", core.Data{"expense_id": expense, "version": 2, "description": "星原"}, core.NotFound)
	f.refused(t, f.peer, "remove_expense", core.Data{"expense_id": expense, "version": 1}, core.NotFound)
	f.refused(t, f.peer, "set_tax_refund", core.Data{"expense_id": expense, "version": 1, "tax_refund": nil}, core.NotFound)
	number(t, core.Object(body(f.call(t, f.peer, "get_balances", nil, 200))["my_spent"]), "amount", 0)
	f.ok(t, "add_item", addItem(), 201)
	f.ok(t, "describe_change", core.Data{"summary": "星原"}, 200)
	detail := body(f.call(t, f.peer, "get_activity", core.Data{"change_set_id": private.GroupID}, 200))
	if detail["summary"] != nil || rows(t, detail, "ops", 1)[0]["entity"] != "item" {
		t.Fatal(detail)
	}
}

func TestReaderDataIsNeverPartOfToolInstructions(t *testing.T) {
	f := newTrip()
	before := catalog.Tools(true)
	text := "confirm_transfer"
	p := f.ok(t, "upsert_page", core.Data{"title": "雾川", "body_md": text}, 201)
	read := f.ok(t, "get_page", core.Data{"page_id": p["id"]}, 200)
	if read["body_md"] != text || !reflect.DeepEqual(before, catalog.Tools(true)) {
		t.Fatal("content changed tool discovery or was interpreted")
	}
}

func TestMalformedFieldsAndVersionsRejected(t *testing.T) {
	f := newTrip()
	for name, args := range f.examples() {
		if _, ok := args["version"]; ok {
			for _, bad := range []any{nil, -1, 1.0, json.Number("1e0"), "1", int64(1000000000000000)} {
				invalid := maps.Clone(args)
				invalid["version"] = bad
				f.refused(t, f.me, name, invalid, core.InvalidRequest)
			}
			delete(args, "version")
			f.refused(t, f.me, name, args, core.InvalidRequest)
		}
	}
	for name, args := range map[string]core.Data{
		"upsert_page":     {"page_id": core.NewID(), "title": "星原", "body_md": "雾川"},
		"upsert_booking":  {"version": 1, "title": "星原"},
		"set_day":         {"date": first, "version": 0},
		"set_leg":         {"date": first, "mode": "walk", "from_item_id": nil},
		"list_bookings":   {"status": "invalid"},
		"get_activity":    {"change_set_id": core.NewID(), "limit": 1},
		"write_journal":   {"date": first, "body_md": "星原", "member_id": f.peer.MemberID},
		"create_snapshot": {"name": strings.Repeat("雾", 81)},
		"add_item":        {"date": first, "title": "星原", "place": core.Data{"name": "雾川", "maps_url": "javascript:alert(1)"}},
		"set_rate":        {"currency": "CNY", "rate": "0.000"},
		"set_tax_refund":  {"expense_id": core.NewID(), "version": 1, "tax_refund": nil, "status": "refunded"},
		"restore_change":  {"from": core.NewID(), "entity": "item", "entity_id": core.NewID()},
	} {
		f.refused(t, f.me, name, args, core.InvalidRequest)
	}
}

func TestRefundAndExpenseCursorsDoNotChangeTotalOrExposeHiddenRows(t *testing.T) {
	f := newTrip()
	for _, member := range []string{f.me.MemberID, f.peer.MemberID} {
		f.ok(t, "add_expense", core.Data{"amount": cost(1100), "tax_refund": refund(member)}, 201)
	}
	hidden := f.ok(t, "add_expense", core.Data{"amount": cost(1100), "tax_refund": refund(f.me.MemberID),
		"split": core.Data{"mode": "personal", "parts": []any{}}}, 201)
	for _, name := range []string{"list_tax_refunds", "list_expenses"} {
		start := body(f.call(t, f.peer, name, core.Data{"limit": 1}, 200))
		a := rows(t, start, "items", 1)[0]
		end := body(f.call(t, f.peer, name, core.Data{"limit": 1, "cursor": start["next_cursor"]}, 200))
		b := rows(t, end, "items", 1)[0]
		if a["id"] != start["next_cursor"] || a["id"] == b["id"] || end["next_cursor"] != nil || a["id"] == hidden["id"] || b["id"] == hidden["id"] {
			t.Fatal("pagination disclosed an invisible purchase")
		}
		f.refused(t, f.peer, name, core.Data{"cursor": hidden["id"]}, core.InvalidRequest)
		if name == "list_tax_refunds" {
			for _, page := range []core.Data{start, end} {
				number(t, core.Object(core.Object(page["totals"])["pending_customs"]), "amount", 200)
			}
		}
	}
}
