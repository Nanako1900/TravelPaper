//go:build integration

package contract_test

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

const (
	secondDay = "2026-12-02"
	lastDay   = "2026-12-03"
)

// No public request is sent. Distinct fixtures make a missing or misbound
// photo observable even though the object store deduplicates identical bytes.
func tripPhotoSource(t *testing.T, v *sdkVisit) *atomic.Int32 {
	t.Helper()
	var seen atomic.Int32
	v.files.ServeExamplePhotos(t, func(w http.ResponseWriter, r *http.Request) {
		n := seen.Add(1)
		if r.Host != "example.com" || r.Method != http.MethodGet || r.TLS == nil || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("invalid photo request")
		}
		switch r.URL.Path {
		case "/failed.png":
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
		case "/redirect.png":
			http.Redirect(w, r, "https://example.com/follow.png", http.StatusFound)
		default:
			w.Header().Set("Content-Type", "image/png")
			frame := image.NewGray(image.Rect(0, 0, 8, 4))
			frame.Pix[0] = byte(n & 0xff)
			if err := png.Encode(w, frame); err != nil {
				t.Error("fixture encoding failed")
			}
		}
	})
	return &seen
}

func linkedPhoto(kind string, id any, name string) object {
	return planOp("add_photo", object{
		"filename": name + ".png", "mime": "image/png", "target": object{"type": kind, "id": id},
		"origin": "external", "source_name": "示例之旅", "source_url": "https://example.com/" + name + ".png",
	})
}

func candidateSlot(checkout string) object {
	details := object{"check_in_date": planDate, "check_out_date": checkout, "check_in_time": "18:00", "check_out_time": "09:00", "guests": 2}
	var options []object
	for i, ref := range []string{"a", "b", "c"} {
		name := []string{"阿树", "小禾", "团团"}[i]
		price := (i + 1) * 1000
		options = append(options, object{
			"ref": ref, "name": name, "note": name + "\n\n雾川", "stay": details,
			"place":    object{"name": name, "address": "雾川 " + ref, "maps_url": "https://example.org/map/" + ref},
			"estimate": object{"min": price, "max": price, "currency": "JPY"}, "estimate_per_person": false,
			"links": []object{{"url": "https://example.org/stay/" + ref, "label": name}},
		})
	}
	args := object{"date": planDate, "type": "stay", "title": "雾川", "decide_by": "2026-11-30",
		"time": object{"kind": "exact", "start": "18:00"}, "stay": details, "candidates": options}
	return object{"tool": "add_item", "ref": "slot", "arguments": args}
}

func threeDayInput(t *testing.T, book string) object {
	t.Helper()
	day := func(date string) object {
		return planOp("set_day", object{"date": date, "version": 0, "city": "雾川", "title": "示例之旅"})
	}
	noon := object{"kind": "period", "label": "noon"}
	clock := func(hhmm string) object { return object{"kind": "exact", "start": hhmm} }
	sight := planItem(planDate, "view", "sight", "星原", clock("09:00"))
	obj(t, sight["arguments"])["highlight"] = true
	metro := planLeg(planDate, object{"ref": "view"}, "$food")
	route := obj(t, metro["arguments"])
	route["mode"], route["line"], route["cost"] = "metro", "Line 2", object{"currency": "JPY", "amount": 150}
	booking := planOp("upsert_booking", object{"item_id": object{"ref": "view"}, "title": "星原", "due_date": "2026-11-30"})
	booking["ref"] = "ticket"
	stay := planItem(secondDay, "stay", "stay", "团团", clock("18:00"))
	obj(t, stay["arguments"])["stay"] = object{"check_in_date": secondDay, "check_out_date": lastDay, "guests": 2}
	ride := planItem(lastDay, "ride", "transport", "星原", clock("17:00"))
	obj(t, ride["arguments"])["transport"] = object{"from": "雾川", "to": "星原", "service": "Express", "pax": 2, "depart_time": "17:00", "arrive_time": "18:00"}
	return object{"book_id": book, "summary": "示例之旅", "ops": []any{
		day(planDate), candidateSlot(secondDay), sight, planItem(planDate, "food", "food", "星原", noon),
		metro, planLeg(planDate, "$food", "$slot"), booking,
		linkedPhoto("day", planDate, "day1"), linkedPhoto("item", "$view", "view"),
		linkedPhoto("candidate", "$a", "a"), linkedPhoto("candidate", object{"ref": "b"}, "b"), linkedPhoto("candidate", "$c", "c"),
		day(secondDay), planItem(secondDay, "food2", "food", "星原", noon), stay,
		planLeg(secondDay, nil, "$food2"), planLeg(secondDay, "$food2", "$stay"),
		linkedPhoto("day", secondDay, "day2"), linkedPhoto("item", "$stay", "stay"),
		day(lastDay), ride, planItem(lastDay, "food3", "food", "星原", noon), planLeg(lastDay, nil, "$food3"), planLeg(lastDay, "$food3", "$ride"), linkedPhoto("day", lastDay, "day3"),
	}}
}

func checkTripDecision(t *testing.T, v *sdkVisit, slot string, decided bool) {
	t.Helper()
	sdk := v.tool(t, "check_book", object{"book_id": v.book}, "")
	web := v.call(t, v.peer, "getCompleteness", v.book, "", 200).body
	if !reflect.DeepEqual(sdk, web) {
		t.Fatal("member and SDK completeness differ")
	}
	days := rowsOf(t, web, "days", 3)
	for i, d := range days {
		if i == 0 && !decided {
			wantFields(t, rowsOf(t, d, "issues", 1)[0], object{"code": "undecided_item", "item_id": slot, "decide_by": "2026-11-30"})
		} else {
			rowsOf(t, d, "issues", 0)
		}
	}
	wantFields(t, sdk, object{"issue_count": map[bool]int{true: 0, false: 1}[decided]})
}

func checkPrivateSlot(t *testing.T, v *sdkVisit, token string, options []object, decided bool) {
	t.Helper()
	view, raw := anonymousShare(t, v.site).read(t, token, "", 200)
	exportExcludes(t, raw, []string{"candidates", "candidate_id", "decide_by", "2026-11-30", "example.com", "/stay/a", "/stay/c"})
	for _, opt := range options {
		if bytes.Contains(raw, []byte(textField(t, opt, "id"))) {
			t.Fatal("candidate ID in public view")
		}
	}
	day := rowsOf(t, view, "days", 3)[0]
	stay := rowsOf(t, day, "items", 3)[2]
	if decided {
		wantFields(t, stay, object{"title": "小禾", "photo": nil})
	} else {
		wantFields(t, stay, object{"title": "雾川", "undecided": true, "photo": nil, "place": nil})
		// Member names may also be property names. Only the public stop must hide them.
		exportExcludes(t, []byte(ledgerInput(t, stay)), []string{"小禾", "阿树", "团团", "/stay/b"})
	}
}

func TestB7SDKThreeDaysOneBatchThreeStaysChooseSecondThenUndo(t *testing.T) {
	v := visit(t)
	v.call(t, v.owner, "patchBook", v.book, `{"end_date":"2026-12-03"}`, 200, "If-Match", `"1"`)
	seen := tripPhotoSource(t, v)
	res := v.tool(t, "apply_changes", threeDayInput(t, v.book), "")
	results := rowsOf(t, res, "results", 25)
	slot := textField(t, results[1], "id")
	for i, date := range []string{planDate, secondDay, lastDay} {
		day := v.tool(t, "get_day", object{"book_id": v.book, "date": date}, "")
		rowsOf(t, day, "items", []int{3, 2, 2}[i])
		rowsOf(t, day, "legs", 2)
	}
	wantFields(t, results[4], object{"mode": "metro", "line": "Line 2", "from_item_id": results[2]["id"], "to_item_id": results[3]["id"]})
	wantFields(t, results[6], object{"item_id": results[2]["id"]})
	if seen.Load() != 8 {
		t.Fatalf("got %d downloads, want 8", seen.Load())
	}
	path := v.book + "/" + slot
	first := v.call(t, v.peer, "getItem", path, "", 200).body
	options := rowsOf(t, first, "candidates", 3)
	wantFields(t, first, object{"undecided": true, "chosen_candidate_id": nil, "version": 1})
	for i, opt := range options {
		photo := results[i+9]
		wantFields(t, opt, object{"photo_ids": []any{photo["id"]}})
		wantFields(t, obj(t, photo["target"]), object{"type": "candidate", "id": opt["id"]})
		v.readImages(t, textField(t, photo, "id"), photo, 1)
	}
	checkTripDecision(t, v, slot, false)
	share := saveShare(t, v.site, v.owner, v.book, 0, `{"enabled":true,"include":{"stay_names":true}}`)
	token := textField(t, share.body, "token")
	checkPrivateSlot(t, v, token, options, false)
	picked := v.tool(t, "choose_candidate", object{"book_id": v.book, "item_id": slot, "candidate_id": options[1]["id"], "version": 1}, "")
	wantFields(t, picked, object{"undecided": false, "title": "小禾", "chosen_candidate_id": options[1]["id"], "version": 2, "cover_photo_id": results[10]["id"]})
	for _, key := range strings.Fields("place estimate estimate_per_person links photo_ids note stay transport") {
		wantFields(t, picked, object{key: options[1][key]})
	}
	checkTripDecision(t, v, slot, true)
	checkPrivateSlot(t, v, token, options, true)
	undo := v.tool(t, "undo_change", object{"book_id": v.book, "change_set_id": picked["change_set_id"]}, "")
	wantFields(t, rowsOf(t, undo, "results", 1)[0], object{"outcome": "reverted", "reason": nil})
	restored := v.call(t, v.peer, "getItem", path, "", 200).body
	wantFields(t, restored, object{"title": "雾川", "undecided": true, "chosen_candidate_id": nil, "candidates": first["candidates"], "version": 3})
	checkTripDecision(t, v, slot, false)
	checkPrivateSlot(t, v, token, options, false)
	if seen.Load() != 8 {
		t.Fatal("reading or choosing refetched an image")
	}
	t.Log("one apply_changes, 3 days, 25 inputs, 6 legs, 8 HTTPS photos, 3 stay candidates. SDK and REST issue_count 1 -> 0 -> 1 after choice and undo. Public candidate lists 0.")
	v.cleanLogs(t)
}
func TestB7SDKCheckoutRoutesUseVerifiedMapsAcrossHotelChanges(t *testing.T) {
	v := visit(t)
	stay := func(date, next, label, name string) object {
		item := planItem(date, label, "stay", name, object{"kind": "exact", "start": "18:00"})
		obj(t, item["arguments"])["stay"] = object{"check_in_date": date, "check_out_date": next}
		return item
	}
	morning := object{"kind": "period", "label": "morning"}
	v.tool(t, "apply_changes", object{"book_id": v.book, "summary": "示例之旅", "ops": []any{
		stay(planDate, secondDay, "first", "小禾"),
		planItem(secondDay, "food", "food", "星原", morning),
		stay(secondDay, lastDay, "second", "团团"),
		planLeg(secondDay, nil, "$food"),
		planItem(lastDay, "view", "sight", "雾川", morning),
		planLeg(lastDay, nil, "$view"),
	}}, "")
	for _, trip := range []struct{ date, origin, link string }{
		{secondDay, "小禾", "https://example.org/route/1"},
		{lastDay, "团团", "https://example.org/route/2"},
	} {
		read := func() object {
			day := v.tool(t, "get_day", object{"book_id": v.book, "date": trip.date}, "")
			return rowsOf(t, day, "legs", 1)[0]
		}
		leg := read()
		if trip.date == secondDay {
			// Even on a hotel change, the morning route starts at the previous hotel.
			wantDirections(t, leg, "小禾 雾川 1 号", "星原 雾川 1 号", "walking")
		} else {
			wantDirections(t, leg, "团团 雾川 1 号", "雾川 雾川 1 号", "walking")
		}
		v.tool(t, "set_leg", object{
			"book_id": v.book, "date": trip.date, "leg_id": leg["id"], "version": leg["version"],
			"from_item_id": nil, "to_item_id": leg["to_item_id"], "mode": "walk",
			"maps_url": trip.link, "note": trip.origin,
		}, "")
		wantFields(t, read(), object{
			"id": leg["id"], "version": 2, "maps_url": trip.link, "note": trip.origin,
			"from_item_id": nil, "to_item_id": leg["to_item_id"],
		})
	}
	v.cleanLogs(t)
}

func TestB7SDKRemoteUploadFailureAndBadReferenceLeaveNoTrip(t *testing.T) {
	v := visit(t)
	seen := tripPhotoSource(t, v)
	day := object{"book_id": v.book, "date": planDate}
	step := planItem(planDate, "view", "sight", "星原", object{"kind": "period", "label": "noon"})
	photo := linkedPhoto("item", object{"ref": "view"}, "view")
	run := func(ops []any, field string) {
		t.Helper()
		result := v.tool(t, "apply_changes", object{"book_id": v.book, "ops": ops}, "invalid_request")
		details := obj(t, obj(t, result["error"])["details"])
		wantFields(t, details, object{"fields": []any{field}})
		if field == "source_url" {
			wantFields(t, details, object{"op_index": 2, "reason": "source_fetch_failed", "hint": "try data_base64"})
		}
		rowsOf(t, v.tool(t, "get_day", day, ""), "items", 0)
		b4Objects(t, v.site, 0)
	}
	run([]any{photo, step}, "ops[0]")
	run([]any{step, photo, linkedPhoto("candidate", object{"ref": "view"}, "room")}, "ops[2]")
	run([]any{step, photo, step}, "ops[2]")
	if seen.Load() != 0 {
		t.Fatal("download before resolving references")
	}
	for _, name := range []string{"failed", "redirect"} {
		run([]any{step, photo, linkedPhoto("day", planDate, name)}, "source_url")
	}
	if seen.Load() != 4 {
		t.Fatal("missing request or followed redirect")
	}
	args := obj(t, linkedPhoto("day", planDate, "good")["arguments"])
	args["book_id"] = v.book
	data := v.tool(t, "add_photo", args, "")
	if seen.Load() != 5 {
		t.Fatal("standalone input was not fetched")
	}
	v.readImages(t, textField(t, data, "id"), object{"photo": object{"origin": "external", "source_name": "示例之旅", "source_url": args["source_url"]}}, 1)
	t.Log("invalid ref and wrong target type made zero requests. 503 and redirect rejected with source_url, no items and no files. Standalone URL image saved and read.")
	v.cleanLogs(t)
}

func TestB7SDKCandidatePhotosAreApprovedAgainstCurrentTargets(t *testing.T) {
	v := visit(t)
	seen := tripPhotoSource(t, v)
	grant := textField(t, v.grant(t), "id")
	v.edit(t, grant, `{"hold_changes":true}`, 1)
	slot := candidateSlot(secondDay)
	photo := linkedPhoto("candidate", object{"ref": "b"}, "b")
	id := v.held(t, "apply_changes", object{"book_id": v.book, "summary": "示例之旅", "ops": []any{slot, photo}})
	rowsOf(t, v.tool(t, "get_day", object{"book_id": v.book, "date": planDate}, ""), "items", 0)
	path := v.book + "/" + id
	approved := v.call(t, v.owner, "confirmChangeSet", path, "", 200)
	wantFields(t, approved.body, object{"status": "applied", "op_count": 2})
	day := v.call(t, v.peer, "getDay", v.book+"/"+planDate, "", 200).body
	parent := rowsOf(t, day, "items", 1)[0]
	option := rowsOf(t, parent, "candidates", 3)[1]
	ids, ok := option["photo_ids"].([]any)
	if !ok || len(ids) != 1 || seen.Load() != 1 {
		t.Fatal("lost or refetched target")
	}
	imageID, ok := ids[0].(string)
	if !ok || imageID == "" {
		t.Fatal("missing photo ID")
	}
	v.readImages(t, imageID, object{"target": object{"type": "candidate", "id": option["id"]}}, 1)
	v.cleanLogs(t)
}

func TestB7SDKRemoteHeldPhotoRejectsLaterConversionToCandidates(t *testing.T) {
	v := visit(t)
	seen := tripPhotoSource(t, v)
	grant := textField(t, v.grant(t), "id")
	v.edit(t, grant, `{"hold_changes":true}`, 1)
	for _, convert := range []bool{false, true} {
		item := v.call(t, v.owner, "createItem", v.book, `{"type":"stay","title":"星原","date":"2026-12-01"}`, 201).body
		itemID := textField(t, item, "id")
		path := v.book + "/" + itemID
		photo := linkedPhoto("item", itemID, "stay")
		id := v.held(t, "apply_changes", object{"book_id": v.book, "summary": "示例之旅", "ops": []any{photo}})
		if convert {
			changed := v.call(t, v.peer, "patchItem", path, `{"candidates":[{"name":"团团"},{"name":"阿树"}]}`, 200, "If-Match", `"1"`)
			option := rowsOf(t, changed.body, "candidates", 2)[0]
			v.call(t, v.peer, "chooseCandidate", path, selectID(textField(t, option, "id")), 200, "If-Match", `"2"`)
		}
		approved := v.call(t, v.owner, "confirmChangeSet", v.book+"/"+id, "", 200)
		current := v.call(t, v.owner, "getItem", path, "", 200).body
		if convert {
			rowsOf(t, approved.body, "skipped", 1)
			if current["cover_photo_id"] != nil {
				t.Fatal("stale target became visible")
			}
		} else {
			wantFields(t, approved.body, object{"op_count": 1, "status": "applied"})
			textField(t, current, "cover_photo_id")
		}
	}
	if seen.Load() != 2 {
		t.Fatal("unexpected extra fetches")
	}
	v.cleanLogs(t)
}
