//go:build integration

package contract_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const planDate = "2026-12-01"

func planOp(tool string, args object) object {
	return object{"tool": tool, "arguments": args}
}

func planItem(date, ref, kind, title string, when object) object {
	step := planOp("add_item", object{
		"date": date, "type": kind, "title": title, "time": when,
		"place": object{"name": title, "address": "雾川 1 号"},
		"note":  "雾川\n\n星原", "estimate": object{"min": 100, "max": 200, "currency": "JPY"},
	})
	step["ref"] = ref
	return step
}

func planLeg(date string, from, to any) object {
	return planOp("set_leg", object{
		"date": date, "from_item_id": from, "to_item_id": to,
		"mode": "walk", "minutes": 15, "cost": object{"amount": 0, "currency": "JPY"}, "cost_per_person": false,
	})
}

func planPhoto(t *testing.T, book, kind, id string) object {
	t.Helper()
	args := b4SDKUpload(book, b4Photo(t, kind, id))
	delete(args, "book_id")
	if kind == "day" {
		args["taken_at"] = id + "T08:00:00Z"
	}
	return planOp("add_photo", args)
}

func oneDayBatch(t *testing.T, book string) object {
	t.Helper()
	day := planOp("set_day", object{"date": planDate, "version": 0, "city": "雾川", "title": "示例之旅"})
	dinner := planItem(planDate, "dinner", "food", "团团", object{"kind": "exact", "start": "19:00"})
	lunch := planItem(planDate, "lunch", "food", "小禾", object{"kind": "period", "label": "中午"})
	view := planItem(planDate, "visit", "sight", "星原", object{"kind": "range", "start": "14:00", "end": "16:00"})
	obj(t, view["arguments"])["highlight"] = true
	ride := planItem(planDate, "ride", "transport", "阿树", object{"kind": "exact", "start": "09:00"})
	info := obj(t, ride["arguments"])
	info["transport"] = object{"from": "雾川", "to": "星原", "service": "Express", "number": "E12", "pax": 2, "booking_rule": "jp.smartex"}
	info["needs_booking"] = true
	page := planOp("upsert_page", object{"title": "星原", "body_md": "雾川\n\n星原", "pinned_date": planDate})
	return object{"book_id": book, "summary": "示例之旅", "ops": []any{
		day, dinner, lunch, view, ride,
		planLeg(planDate, "$ride", "$lunch"), planLeg(planDate, "$lunch", "$visit"), planLeg(planDate, "$visit", "$dinner"),
		planPhoto(t, book, "day", planDate), planPhoto(t, book, "item", "$visit"), page,
	}}
}

func TestB7SDKIntercityStopsNeedStationAddressesAndBothAdjacentLegs(t *testing.T) {
	v := visit(t)
	clock := func(start string) object { return object{"kind": "exact", "start": start} }
	ride := func(ref, start, from, to string) object {
		op := planItem(secondDay, ref, "transport", "Express", clock(start))
		args := obj(t, op["arguments"])
		args["transport"] = object{"from": from, "to": to, "service": "Express", "pax": 2}
		args["place"] = object{"name": "雾川"}
		return op
	}
	stay := planItem(planDate, "stay", "stay", "小禾", clock("18:00"))
	obj(t, stay["arguments"])["stay"] = object{"check_in_date": planDate, "check_out_date": lastDay}
	submit := func(ops ...object) []object {
		t.Helper()
		batch := v.tool(t, "apply_changes", object{"book_id": v.book, "ops": ops, "summary": "示例之旅"}, "")
		return rowsOf(t, batch, "results", len(ops))
	}
	rows := submit(stay, planOp("set_day", object{"date": secondDay, "version": 0, "city": "雾川", "title": "示例之旅"}),
		planPhoto(t, v.book, "day", secondDay), ride("in", "09:00", "星原", "雾川"),
		planItem(secondDay, "lunch", "food", "团团", clock("12:00")), ride("out", "18:00", "雾川", "星原"))
	in, lunch, out := rows[3], rows[4], rows[5]
	check := func(want []any) {
		t.Helper()
		report := v.tool(t, "check_book", object{"book_id": v.book, "date": secondDay}, "")
		wantFields(t, report, object{"issue_count": len(want)})
		wantFields(t, rowsOf(t, report, "days", 1)[0], object{"date": secondDay, "issues": want})
	}
	check([]any{
		object{"code": "missing_address", "item_id": in["id"]}, object{"code": "missing_address", "item_id": out["id"]},
		object{"code": "missing_leg", "from_item_id": in["id"], "to_item_id": lunch["id"]},
		object{"code": "missing_leg", "from_item_id": lunch["id"], "to_item_id": out["id"]},
	})
	address := func(item object) object {
		return planOp("update_item", object{"item_id": item["id"], "version": item["version"],
			"place": object{"name": "雾川", "address": "雾川 2 号"}})
	}
	submit(address(in), address(out), planLeg(secondDay, in["id"], lunch["id"]), planLeg(secondDay, lunch["id"], out["id"]))
	check([]any{})
	t.Log("check_book: two missing_address and two missing_leg -> 0 after place.address and both item-to-item legs")
	v.cleanLogs(t)
}

func TestB7SDKPlansCompleteDayThenNamesOnlyRemovedLegAndPhotos(t *testing.T) {
	v := visit(t)
	v.edit(t, textField(t, v.grant(t), "id"), `{"can_create_books":true}`, 1)
	prompts, err := v.client.ListPrompts(t.Context(), nil)
	testdb.Require(t, err)
	if len(prompts.Prompts) != 1 || prompts.Prompts[0].Name != "plan-trip" {
		t.Fatal("missing plan-trip")
	}
	prompt, err := v.client.GetPrompt(t.Context(), &sdk.GetPromptParams{Name: "plan-trip"})
	testdb.Require(t, err)
	if len(prompt.Messages) != 1 {
		t.Fatal("expected a single plan-trip message")
	}
	message, isText := prompt.Messages[0].Content.(*sdk.TextContent)
	if !isText || !strings.Contains(message.Text, v.client.InitializeResult().Instructions) {
		t.Fatal("prompt must contain the same instructions")
	}
	v.tools(t, true)
	book := v.tool(t, "create_book", object{"title": "示例之旅", "start_date": planDate, "end_date": planDate, "timezone": "Asia/Tokyo", "local_currency": "JPY", "settle_currency": "CNY"}, "")
	v.book = textField(t, book, "id")
	v.tool(t, "describe_change", object{"book_id": v.book, "summary": "示例之旅"}, "")
	invite := v.call(t, v.owner, "setInvite", v.book, `{"enabled":true}`, 200)
	token, ok := strings.CutPrefix(textField(t, invite.body, "url"), v.local.URL+"/join/")
	if !ok || token == "" {
		t.Fatal("invalid local invite")
	}
	v.call(t, v.peer, "acceptInvite", token, "", 201)
	scope := object{"book_id": v.book}
	v.tool(t, "get_book", scope, "")
	date := object{"book_id": v.book, "date": planDate}
	rowsOf(t, v.tool(t, "get_day", date, ""), "items", 0)
	batch := v.tool(t, "apply_changes", oneDayBatch(t, v.book), "")
	results := rowsOf(t, batch, "results", 11)
	group := textField(t, batch, "change_set_id")
	change := v.call(t, v.peer, "getChangeSet", v.book+"/"+group, "", 200).body
	wantFields(t, change, object{"summary": "示例之旅", "status": "applied", "op_count": 12})
	day := v.tool(t, "get_day", date, "")
	peer := v.call(t, v.peer, "getDay", v.book+"/"+planDate, "", 200).body
	for _, key := range []string{"day", "items", "legs"} {
		if !reflect.DeepEqual(peer[key], day[key]) {
			t.Fatalf("website did not see %s", key)
		}
	}
	items := rowsOf(t, day, "items", 4)
	for i, j := range []int{4, 2, 3, 1} {
		wantFields(t, items[i], object{"id": results[j]["id"]})
	}
	wantFields(t, items[1], object{"time": object{"kind": "period", "label": "中午"}})
	wantFields(t, items[2], object{"cover_photo_id": results[9]["id"], "highlight": true})
	wantFields(t, obj(t, day["day"]), object{"photo_id": results[8]["id"], "city": "雾川", "title": "示例之旅"})
	booking := rowsOf(t, v.tool(t, "list_bookings", scope, ""), "items", 1)[0]
	wantFields(t, booking, object{"id": items[0]["booking_id"], "item_id": items[0]["id"], "status": "todo"})
	rowsOf(t, v.tool(t, "list_pages", scope, ""), "items", 1)
	for i, leg := range rowsOf(t, day, "legs", 3) {
		wantFields(t, leg, object{"from_item_id": items[i]["id"], "to_item_id": items[i+1]["id"], "mode": "walk", "minutes": 15})
	}
	wantFields(t, results[8], object{"taken_at": planDate + "T08:00:00Z"})
	wantFields(t, results[9], object{"taken_at": nil})
	for _, photo := range results[8:10] {
		if photo["urls"] != nil || photo["_object"] != nil || photo["data_base64"] != nil {
			t.Fatal("storage metadata or content in batch reply")
		}
		v.readImages(t, textField(t, photo, "id"), photo, 1)
	}
	check := func(expected []any) {
		t.Helper()
		actual := v.tool(t, "check_book", scope, "")
		web := v.call(t, v.peer, "getCompleteness", v.book, "", 200)
		want := object{"days": []any{object{"date": planDate, "issues": expected}}, "issue_count": float64(len(expected))}
		if !reflect.DeepEqual(actual, want) || !reflect.DeepEqual(web.body, want) || !reflect.DeepEqual(v.tool(t, "check_book", date, ""), want) {
			t.Fatalf("SDK and REST must both return exactly the expected %d issues", len(expected))
		}
		raw, err := json.Marshal(actual)
		testdb.Require(t, err)
		t.Logf("check_book = GET /completeness = %s", raw)
	}
	t.Log("apply_changes: 11 inputs, 12 applied operations in one change set, 4 items, 3 legs, 2 photos, 1 linked booking, 1 page")
	check([]any{})
	// Use the web DELETE because the MCP surface has no leg deletion tool.
	v.call(t, v.peer, "deleteLeg", v.book+"/"+textField(t, results[6], "id"), "", 204, "If-Match", `"1"`)
	for _, photo := range results[8:10] {
		v.tool(t, "remove_photo", object{"book_id": v.book, "attachment_id": photo["id"], "version": photo["version"]}, "")
	}
	check([]any{
		object{"code": "missing_day_photo"},
		object{"code": "missing_item_photo", "item_id": items[2]["id"]},
		object{"code": "missing_leg", "from_item_id": items[1]["id"], "to_item_id": items[2]["id"]},
	})
	v.cleanLogs(t)
}

func TestB7SDKChecksOnlyReadableBooksAndReorderingRequiresWriteAccess(t *testing.T) {
	v := visit(t)
	other := textField(t, v.call(t, v.owner, "createBook", "", exampleBook, 201).body, "id")
	v.tool(t, "check_book", object{"book_id": other}, "not_found")
	reorder := object{"book_id": other, "date": planDate, "items": []any{}}
	v.tool(t, "reorder_day", reorder, "not_found")
	v.tool(t, "apply_changes", oneDayBatch(t, other), "not_found")
	wantProblem(t, v.call(t, v.owner, "getCompleteness", other, "", 404, v.bearer()...), "not_found", nil)
	v.edit(t, textField(t, v.grant(t), "id"), `{"access":"read"}`, 1)
	content := v.tool(t, "check_book", object{"book_id": v.book}, "")
	rowsOf(t, content, "days", 5)
	web := v.call(t, browser{}, "getCompleteness", v.book, "", 200, v.bearer()...)
	if !reflect.DeepEqual(web.body, content) {
		t.Fatal("read grant saw different gaps through REST and MCP")
	}
	reorder["book_id"] = v.book
	v.tool(t, "reorder_day", reorder, "forbidden")
	v.tool(t, "apply_changes", oneDayBatch(t, v.book), "forbidden")
	v.wantDay(t, planDate, 0)
	v.cleanLogs(t)
}

func TestB7SDKApprovedPlanIncludesPhotoBytesAndUndoRestoresEmptyDay(t *testing.T) {
	v := visit(t)
	scope := object{"book_id": v.book, "date": planDate}
	check := func() object {
		t.Helper()
		return rowsOf(t, v.tool(t, "check_book", scope, ""), "days", 1)[0]
	}
	before := check()
	rowsOf(t, before, "issues", 4)
	v.edit(t, textField(t, v.grant(t), "id"), `{"hold_changes":true}`, 1)
	group := v.held(t, "apply_changes", oneDayBatch(t, v.book))
	v.wantDay(t, planDate, 0)
	if !reflect.DeepEqual(check(), before) {
		t.Fatal("pending itinerary visible before approval")
	}
	path := v.book + "/" + group
	applied := v.call(t, v.owner, "confirmChangeSet", path, "", 200)
	wantFields(t, applied.body, object{"status": "applied", "op_count": 12})
	rowsOf(t, check(), "issues", 0)
	day := v.call(t, v.peer, "getDay", v.book+"/"+planDate, "", 200).body
	visit := rowsOf(t, day, "items", 4)[2]
	for _, id := range []string{textField(t, obj(t, day["day"]), "photo_id"), textField(t, visit, "cover_photo_id")} {
		b4Download(t, v.site, v.peer, v.book+"/"+id, "getAttachmentContent", "image/jpeg", `inline; filename="image.jpg"`)
	}
	undo := v.call(t, v.owner, "revertChangeSet", path, "", 200)
	for _, op := range rowsOf(t, undo.body, "results", 12) {
		wantFields(t, op, object{"outcome": "reverted", "reason": nil})
	}
	if !reflect.DeepEqual(check(), before) {
		t.Fatal("web reversal left planned records visible")
	}
	v.cleanLogs(t)
}

func reorderArgs(t *testing.T, v *sdkVisit, order []string, links []string) object {
	t.Helper()
	day := v.tool(t, "get_day", object{"book_id": v.book, "date": planDate}, "")
	var items []any
	for i, item := range rowsOf(t, day, "items", len(order)) {
		wantFields(t, item, object{"id": order[i]})
		items = append(items, object{"item_id": item["id"], "version": item["version"]})
	}
	legs := make([]any, 0, len(links))
	for i, leg := range rowsOf(t, day, "legs", len(links)) {
		wantFields(t, leg, object{"id": links[i]})
		legs = append(legs, object{"leg_id": leg["id"], "version": leg["version"]})
	}
	return object{"book_id": v.book, "date": planDate, "items": items, "legs": legs}
}

func TestB7SDKReorderRejectsStaleVersionsRetainsAdjacentLegsAndUndoes(t *testing.T) {
	v := visit(t)
	var ids, links []string
	for _, start := range []string{"09:00", "10:00", "11:00", "12:00"} {
		input := object{"date": planDate, "title": "雾川", "time": object{"kind": "exact", "start": start}}
		item := v.call(t, v.peer, "createItem", v.book, ledgerInput(t, input), 201)
		ids = append(ids, textField(t, item.body, "id"))
	}
	for i := range len(ids) - 1 {
		leg := v.call(t, v.peer, "upsertLeg", v.book, itineraryRoute(ids[i], ids[i+1]), 201)
		links = append(links, textField(t, leg.body, "id"))
	}
	before := reorderArgs(t, v, ids, links)
	v.call(t, v.peer, "patchDay", v.book+"/"+planDate, `{"city":"雾川"}`, 200, "If-Match", `"0"`)
	for i, start := range []string{"13:00", "14:00"} {
		v.call(t, v.peer, "patchItem", v.book+"/"+ids[i], ledgerInput(t, object{"time": object{"start": start}}), 200, "If-Match", `"1"`)
	}
	current := reorderArgs(t, v, ids, links)
	stale := v.tool(t, "reorder_day", before, "version_conflict")
	details := obj(t, obj(t, stale["error"])["details"])
	wantFields(t, obj(t, details["current"]), object{"date": planDate, "version": 1, "items": current["items"]})
	v.call(t, v.peer, "patchLeg", v.book+"/"+links[1], `{"minutes":25}`, 200, "If-Match", `"1"`)
	stale = v.tool(t, "reorder_day", current, "version_conflict")
	details = obj(t, obj(t, stale["error"])["details"])
	current = reorderArgs(t, v, ids, links)
	wantFields(t, obj(t, details["current"]), object{"legs": current["legs"]})
	res := v.tool(t, "reorder_day", current, "")
	sorted := []string{ids[2], ids[3], ids[0], ids[1]}
	retained := []string{links[2], links[0]}
	after := reorderArgs(t, v, sorted, retained)
	wantFields(t, res, object{"date": planDate, "items": after["items"]})
	group := textField(t, res, "change_set_id")
	ops := rowsOf(t, v.call(t, v.peer, "getChangeSet", v.book+"/"+group, "", 200).body, "ops", 3)
	wantFields(t, ops[0], object{"entity": "leg", "action": "delete", "entity_id": links[1]})
	noOp := v.tool(t, "reorder_day", after, "")
	if len(noOp) != 2 || !reflect.DeepEqual(noOp["items"], after["items"]) || noOp["date"] != planDate {
		t.Fatal("repeating the request on an already sorted day changed its versions or created a group")
	}
	undo := v.tool(t, "undo_change", object{"book_id": v.book, "change_set_id": group}, "")
	for _, op := range rowsOf(t, undo, "results", 3) {
		wantFields(t, op, object{"outcome": "reverted", "reason": nil})
	}
	reorderArgs(t, v, ids, links)
	restored := v.tool(t, "get_day", object{"book_id": v.book, "date": planDate}, "")
	wantFields(t, rowsOf(t, restored, "legs", 3)[1], object{"id": links[1], "minutes": 25})
	redo := v.call(t, v.owner, "revertChangeSet", v.book+"/"+textField(t, undo, "change_set_id"), "", 200)
	for _, op := range rowsOf(t, redo.body, "results", 3) {
		wantFields(t, op, object{"outcome": "reverted", "reason": nil})
	}
	reorderArgs(t, v, sorted, retained)
	v.cleanLogs(t)
}

func TestB7SDKHeldReorderRechecksUnmovedItemsAndAppliesOnlyFreshOrder(t *testing.T) {
	v := visit(t)
	var ids []string
	for _, start := range []string{"12:00", "19:00"} {
		input := object{"date": planDate, "title": "星原", "time": object{"kind": "exact", "start": start}}
		item := v.call(t, v.peer, "createItem", v.book, ledgerInput(t, input), 201)
		ids = append(ids, textField(t, item.body, "id"))
	}
	leg := v.call(t, v.peer, "upsertLeg", v.book, itineraryRoute(ids[0], ids[1]), 201)
	links := []string{textField(t, leg.body, "id")}
	v.call(t, v.peer, "patchItem", v.book+"/"+ids[1], `{"time":{"start":"09:00"}}`, 200, "If-Match", `"1"`)
	v.edit(t, textField(t, v.grant(t), "id"), `{"hold_changes":true}`, 1)
	hold := func() string {
		t.Helper()
		args := reorderArgs(t, v, ids, links)
		group := v.held(t, "reorder_day", args)
		reorderArgs(t, v, ids, links)
		return v.book + "/" + group
	}
	// The first item moves. The second keeps its sort key, but its latest
	// version still matters when approving the change to the whole day.
	path := hold()
	pending := v.call(t, v.owner, "getChangeSet", path, "", 200)
	wantFields(t, rowsOf(t, pending.body, "ops", 2)[1], object{"entity_id": ids[0], "action": "move"})
	v.call(t, v.peer, "patchItem", v.book+"/"+ids[1], `{"title":"雾川"}`, 200, "If-Match", `"2"`)
	rejected := v.call(t, v.owner, "confirmChangeSet", path, "", 200)
	wantFields(t, rejected.body, object{"status": "discarded"})
	for _, skip := range rowsOf(t, rejected.body, "skipped", 2) {
		wantFields(t, skip, object{"outcome": "skipped", "reason": "changed_since"})
	}
	fresh := hold()
	applied := v.call(t, v.owner, "confirmChangeSet", fresh, "", 200)
	wantFields(t, applied.body, object{"status": "applied", "op_count": 2})
	reorderArgs(t, v, []string{ids[1], ids[0]}, nil)
	v.call(t, v.owner, "revertChangeSet", fresh, "", 200)
	reorderArgs(t, v, ids, links)
	v.cleanLogs(t)
}

func TestB7SDKSevenDaysWithOvernightRoutesBecomeCompleteOnOneApproval(t *testing.T) {
	v := visit(t)
	v.edit(t, textField(t, v.grant(t), "id"), `{"can_create_books":true}`, 1)
	const checkout = "2026-12-07"
	book := v.tool(t, "create_book", object{"title": "示例之旅", "start_date": planDate, "end_date": checkout, "timezone": "Asia/Tokyo", "local_currency": "JPY", "settle_currency": "CNY"}, "")
	v.book = textField(t, book, "id")
	scope := object{"book_id": v.book}
	v.tool(t, "describe_change", object{"book_id": v.book, "summary": "示例之旅"}, "")
	var ops []any
	for _, n := range []string{"1", "2", "3", "4", "5", "6", "7"} {
		date := "2026-12-0" + n
		day := planOp("set_day", object{"date": date, "version": 0, "city": "雾川", "title": "示例之旅"})
		lunch := planItem(date, "lunch"+n, "food", "小禾", object{"kind": "period", "label": "中午"})
		visit := planItem(date, "visit"+n, "sight", "星原", object{"kind": "period", "label": "上午"})
		obj(t, visit["arguments"])["highlight"] = true
		ops = append(ops, day, lunch, visit)
		if date == planDate {
			stay := planItem(date, "stay", "stay", "团团", object{"kind": "exact", "start": "19:00"})
			data := obj(t, stay["arguments"])
			data["stay"] = object{"check_in_date": date, "check_out_date": checkout, "guests": 2}
			data["needs_booking"] = true
			ops = append(ops, stay, planPhoto(t, v.book, "item", "$stay"))
		}
		link := func(from, to any) { ops = append(ops, planLeg(date, from, to)) }
		if date != planDate {
			link(nil, "$visit"+n)
		}
		link("$visit"+n, "$lunch"+n)
		switch date {
		case planDate:
			link("$lunch"+n, "$stay")
		case checkout:
			// No overnight stay on the last day.
		default:
			link("$lunch"+n, nil)
		}
		ops = append(ops, planPhoto(t, v.book, "day", date), planPhoto(t, v.book, "item", "$visit"+n))
	}
	group := v.held(t, "apply_changes", object{"book_id": v.book, "ops": ops, "summary": "示例之旅"})
	for _, day := range rowsOf(t, v.tool(t, "check_book", scope, ""), "days", 7) {
		rowsOf(t, day, "issues", 4)
	}
	path := v.book + "/" + group
	confirmed := v.call(t, v.owner, "confirmChangeSet", path, "", 200)
	wantFields(t, confirmed.body, object{"status": "applied", "op_count": 57})
	check := v.tool(t, "check_book", scope, "")
	website := v.call(t, v.owner, "getCompleteness", v.book, "", 200).body
	wantFields(t, check, object{"issue_count": 0})
	if !reflect.DeepEqual(check, website) {
		t.Fatal("approved itinerary differs from website")
	}
	for _, day := range rowsOf(t, check, "days", 7) {
		rowsOf(t, day, "issues", 0)
	}
	for _, expected := range []struct {
		date        string
		items, legs int
	}{
		{planDate, 3, 2}, {"2026-12-02", 2, 3}, {checkout, 2, 2},
	} {
		day := v.tool(t, "get_day", object{"book_id": v.book, "date": expected.date}, "")
		rowsOf(t, day, "items", expected.items)
		routes := rowsOf(t, day, "legs", expected.legs)
		if expected.date == "2026-12-02" && (routes[0]["from_item_id"] != nil || routes[2]["to_item_id"] != nil) {
			t.Fatal("missing overnight endpoints")
		}
	}
	t.Logf("apply_changes: %d inputs, held. One approval applied 57 operations. check_book and GET /completeness: all 7 days have zero issues.", len(ops))
	v.cleanLogs(t)
}
