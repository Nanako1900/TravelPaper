//go:build integration

package contract_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

// An invented receipt with just a currency and an amount.
func b4Receipt(t *testing.T) b4Form {
	t.Helper()
	im := image.NewGray(image.Rect(0, 0, 80, 24))
	draw.Draw(im, im.Bounds(), image.White, image.Point{}, draw.Src)
	pen := font.Drawer{Dst: im, Src: image.Black, Face: basicfont.Face7x13, Dot: fixed.P(6, 16)}
	pen.DrawString("JPY 5000")
	var out bytes.Buffer
	if err := png.Encode(&out, im); err != nil {
		t.Fatal(err)
	}
	return b4Form{filename: "雾川.png", media: "image/png", file: out.Bytes()}
}

func (v *sdkVisit) readImages(t *testing.T, id string, want object, pages int) []image.Image {
	t.Helper()
	args := object{"book_id": v.book, "attachment_id": id}
	result, err := v.client.CallTool(t.Context(), &sdk.CallToolParams{Name: "get_attachment", Arguments: args})
	if err != nil || result == nil || result.IsError || len(result.Content) != 1+pages {
		t.Fatalf("wanted metadata and %d JPEG blocks, protocol error %T", pages, err)
	}
	data := toolData(t, "get_attachment", result, "")
	wantFields(t, data, want)
	first, _ := result.Content[0].(*sdk.TextContent)
	for _, bad := range []string{"/attachments/", "_object", "_digest", "data_base64", "urls"} {
		if strings.Contains(first.Text, bad) {
			t.Fatalf("unexpected %s in SDK content", bad)
		}
	}
	var images []image.Image
	for _, content := range result.Content[1:] {
		block, ok := content.(*sdk.ImageContent)
		if !ok || block.MIMEType != "image/jpeg" {
			t.Fatal("expected a JPEG image block")
		}
		decoded, err := jpeg.Decode(bytes.NewReader(block.Data))
		if err != nil {
			t.Fatal(err)
		}
		images = append(images, decoded)
	}
	return images
}

func TestB4SDKReadsReceiptFilesExpenseAndUndoesBoth(t *testing.T) {
	v := visit(t)
	v.call(t, v.owner, "setRate", v.book+"/JPY", `{"rate":"0.0485"}`, 201)
	f := b4Receipt(t)
	other := f.send(t, v.site, v.peer, "uploadAttachment", v.book, 201)
	uploaded := f.send(t, v.site, v.owner, "uploadAttachment", v.book, 201)
	id := textField(t, uploaded.body, "id")
	scope := object{"book_id": v.book}
	listing := v.tool(t, "list_inbox", scope, "")
	want := object{"id": id, "role": "inbox", "visibility": "private", "target": nil, "version": 1, "filename": f.filename}
	wantFields(t, rowsOf(t, listing, "items", 1)[0], want)
	v.tool(t, "get_attachment", object{"book_id": v.book, "attachment_id": other.body["id"]}, "not_found")
	single := v.readImages(t, id, want, 1)[0]
	if single.Bounds() != image.Rect(0, 0, 80, 24) {
		t.Fatal("lost receipt dimensions")
	}
	// Check each column of the recovered image against the drawn text.
	src, err := png.Decode(bytes.NewReader(f.file))
	if err != nil {
		t.Fatal(err)
	}
	for y := range 24 {
		for x := range 80 {
			orig, _, _, _ := src.At(x, y).RGBA()
			decoded, _, _, _ := single.At(x, y).RGBA()
			if (orig < 32768) != (decoded < 32768) {
				t.Fatal("receipt amount lost in JPEG preview")
			}
		}
	}
	t.Log("list_inbox returned only the owner's file, get_attachment delivered one decodable 80x24 JPEG with the receipt text")
	amount := object{"amount": 5000, "currency": "JPY"}
	expense := v.tool(t, "add_expense", object{"book_id": v.book, "amount": amount}, "")
	eid, group := textField(t, expense, "id"), textField(t, expense, "change_set_id")
	if !core.ValidID(group) || group == uploaded.header.Get("X-Change-Set") {
		t.Fatal("expected a new group for the AI edit")
	}
	path := v.book + "/" + eid
	shared := v.call(t, v.peer, "getExpense", path, "", 200).body
	wantMoney(t, shared, "amount", "JPY", 5000)
	wantMoney(t, shared, "effective", "CNY", 24250)
	wantMoney(t, expense, "amount", "JPY", 5000)
	wantFields(t, shared, object{"attachment_ids": []any{}})
	destination := b4Target("expense", eid)
	filed := v.tool(t, "file_inbox_item", object{"book_id": v.book, "attachment_id": id, "target": destination, "version": 1}, "")
	wantFields(t, filed, object{"id": id, "target": destination, "version": 2, "change_set_id": group, "role": "receipt", "visibility": "book"})
	rowsOf(t, v.tool(t, "list_inbox", scope, ""), "items", 0)
	wantFields(t, v.call(t, v.peer, "getExpense", path, "", 200).body, object{"attachment_ids": []any{id}})
	groupData := v.call(t, v.owner, "getChangeSet", v.book+"/"+group, "", 200).body
	wantFields(t, groupData, object{"status": "applied", "op_count": 2})
	wantFields(t, obj(t, groupData["actor"]), object{"via": "mcp", "member_id": v.member})
	peer := v.call(t, v.peer, "getAttachment", v.book+"/"+id, "", 200)
	wantFields(t, peer.body, object{"target": destination, "role": "receipt"})
	v.readImages(t, id, object{"id": id, "role": "receipt", "target": destination, "version": 2}, 1)
	before := b4Download(t, v.site, v.peer, v.book+"/"+id, "getAttachmentContent", "image/png", `inline; filename="image.png"`)
	t.Log("add_expense and file_inbox_item shared one applied group, op_count=2, peer read the expense immediately and the receipt after filing")
	undo := v.tool(t, "undo_change", object{"book_id": v.book, "change_set_id": group}, "")
	for _, op := range rowsOf(t, undo, "results", 2) {
		wantFields(t, op, object{"outcome": "reverted", "reason": nil})
	}
	for _, reader := range []browser{v.owner, v.peer} {
		wantProblem(t, v.call(t, reader, "getExpense", path, "", 404), "not_found", nil)
	}
	want["version"] = 3
	wantFields(t, rowsOf(t, v.tool(t, "list_inbox", scope, ""), "items", 1)[0], want)
	wantProblem(t, v.call(t, v.peer, "getAttachmentContent", v.book+"/"+id, "", 404), "not_found", nil)
	after := b4Download(t, v.site, v.owner, v.book+"/"+id, "getAttachmentContent", "image/png", `inline; filename="image.png"`)
	if !bytes.Equal(before, after) {
		t.Fatal("undo changed the receipt bytes")
	}
	t.Log("undo_change reverted both operations, expense=404, owner inbox version=3, peer file=404, original sanitized bytes intact")
	v.cleanLogs(t)
}

func TestB4SDKReceiptRespectsSettlementWhenOnlyExpenseLacksRate(t *testing.T) {
	v := visit(t)
	f := b4Receipt(t)
	uploaded := f.send(t, v.site, v.owner, "uploadAttachment", v.book, 201)
	id := textField(t, uploaded.body, "id")
	expense := v.tool(t, "add_expense", object{"book_id": v.book, "amount": object{"amount": 5000, "currency": "JPY"}}, "")
	wantFields(t, expense, object{"effective": nil})
	wantFields(t, v.call(t, v.owner, "listBalances", v.book, "", 200).body, object{"settled": false})
	target := b4Target("expense", textField(t, expense, "id"))
	filed := v.tool(t, "file_inbox_item", object{"book_id": v.book, "attachment_id": id, "version": 1, "target": target}, "")
	wantFields(t, filed, object{"id": id, "version": 2, "role": "receipt", "target": target})
	wantFields(t, v.call(t, v.peer, "getAttachment", v.book+"/"+id, "", 200).body, object{"id": id, "version": 2, "role": "receipt", "target": target})
	t.Log("missing rate, effective=null, settled=false, receipt immediately visible to peer")
	v.cleanLogs(t)
}

func TestB6SDKReceiptOnBalancedSharedExpenseIsHeldUntilConfirmation(t *testing.T) {
	v := visit(t)
	f := b4Receipt(t)
	uploaded := f.send(t, v.site, v.owner, "uploadAttachment", v.book, 201)
	id := textField(t, uploaded.body, "id")
	expense := v.tool(t, "add_expense", object{"book_id": v.book, "amount": object{"amount": 5000, "currency": "CNY"},
		"split": object{"mode": "subset", "parts": []object{{"member_id": v.member}}}}, "")
	wantMoney(t, expense, "effective", "CNY", 5000)
	wantFields(t, v.call(t, v.owner, "listBalances", v.book, "", 200).body, object{"settled": true})
	target := b4Target("expense", textField(t, expense, "id"))
	group := v.held(t, "file_inbox_item", object{"book_id": v.book, "attachment_id": id, "version": 1, "target": target})
	if group == textField(t, expense, "change_set_id") {
		t.Fatal("settled ledger edit appended to the applied group")
	}
	path := v.book + "/" + id
	wantFields(t, v.call(t, v.owner, "getAttachment", path, "", 200).body, uploaded.body)
	wantProblem(t, v.call(t, v.peer, "getAttachmentContent", path, "", 404), "not_found", nil)
	confirmed := v.call(t, v.owner, "confirmChangeSet", v.book+"/"+group, "", 200)
	wantFields(t, confirmed.body, object{"status": "applied", "op_count": 1})
	wantFields(t, v.call(t, v.peer, "getAttachment", path, "", 200).body, object{"version": 2, "role": "receipt", "target": target})
	t.Log("shared expense fully priced, zero balances, settled=true, filing held separately until confirmation")
	v.cleanLogs(t)
}

func b4SDKUpload(book string, f b4Form) object {
	args := object{"book_id": book, "data_base64": base64.StdEncoding.EncodeToString(f.file), "mime": f.media, "filename": f.filename}
	if f.target != nil {
		args["target"] = f.target
	}
	maps.Copy(args, f.photo)
	return args
}

func TestB4SDKInlineFileOverRPCDefaultBudget(t *testing.T) {
	v := visit(t)
	f := b4PNG(t)
	data := f.padded(t, 2<<20)
	args := b4SDKUpload(v.book, data)
	record := v.tool(t, "attach_file", args, "")
	wantFields(t, record, object{"size": len(f.file), "role": "inbox", "version": 1, "mime": f.media})
	id := textField(t, record, "id")
	live := v.call(t, v.owner, "getAttachment", v.book+"/"+id, "", 200)
	b4VisiblePNG(t, v.site, v.owner, v.book, live.body)
	b4Objects(t, v.site, 1)
	v.cleanLogs(t)
	if strings.Contains(v.logs.String(), textField(t, args, "data_base64")[:64]) {
		t.Fatal("inline image bytes in logs")
	}
}

func TestB4SDKReadsPDFPagesInOrderAndUsesCurrentPhotoVersions(t *testing.T) {
	v := visit(t)
	f := b4Form{filename: "星原.pdf", media: "application/pdf", file: b4PDF(true)}
	file := f.send(t, v.site, v.owner, "uploadAttachment", v.book, 201)
	id := textField(t, file.body, "id")
	pages := v.readImages(t, id, object{"id": id, "mime": "application/pdf", "target": nil}, 2)
	for i, p := range pages {
		r, _, b, _ := p.At(p.Bounds().Dx()/2, p.Bounds().Dy()/2).RGBA()
		if i == 0 && r <= b || i == 1 && b <= r {
			t.Fatalf("incorrect PDF page %d", i+1)
		}
	}
	inline := v.tool(t, "attach_file", b4SDKUpload(v.book, b4PNG(t)), "")
	wantFields(t, inline, object{"role": "inbox", "version": 1, "target": nil})
	photo := b4Photo(t, "day", "2026-12-01")
	args := b4SDKUpload(v.book, photo)
	delete(args, "source_name")
	v.tool(t, "add_photo", args, "invalid_request")
	args["source_name"] = photo.photo["source_name"]
	for _, key := range []string{"author", "license"} {
		args[key] = "星原"
		v.tool(t, "add_photo", args, "invalid_request")
		delete(args, key)
	}
	added := v.tool(t, "add_photo", args, "")
	wantFields(t, added, object{"role": "photo", "photo": photo.photo, "target": photo.target, "version": 1})
	photoID := textField(t, added, "id")
	v.readImages(t, photoID, object{"photo": photo.photo, "target": photo.target}, 1)
	check := func(want any) {
		days := v.call(t, v.peer, "listDays", v.book, "", 200)
		wantFields(t, rowsOf(t, days.body, "items", 5)[0], object{"photo_id": want})
	}
	check(photoID)
	remove := object{"book_id": v.book, "attachment_id": photoID, "version": 2}
	v.tool(t, "remove_photo", remove, "version_conflict")
	check(photoID)
	remove["version"] = 1
	removed := v.tool(t, "remove_photo", remove, "")
	wantFields(t, removed, object{"id": photoID, "version": 2, "deleted": true})
	check(nil)
	v.tool(t, "get_attachment", object{"book_id": v.book, "attachment_id": photoID}, "not_found")
	rules := v.tool(t, "get_rules", object{"country": "jp"}, "")
	public := v.call(t, browser{}, "getRules", "jp", "", 200)
	if !reflect.DeepEqual(rules, public.body) {
		t.Fatal("rules differ across transports")
	}
	sites := rowsOf(t, rules, "booking", 2)
	wantFields(t, sites[0], object{"key": "jp.ekinet"})
	wantFields(t, sites[1], object{"key": "jp.smartex"})
	t.Log("get_attachment delivered 2 PDF pages in order, add_photo and remove_photo checked attribution and versions, get_rules matched public REST")
	v.cleanLogs(t)
}

func TestB4SDKAllFileToolsHideUnselectedAndForeignBooks(t *testing.T) {
	v := visit(t)
	for _, owner := range []browser{v.owner, v.peer} {
		book := textField(t, v.call(t, owner, "createBook", "", exampleBook, 201).body, "id")
		imageFile := b4PNG(t)
		inbox := imageFile.send(t, v.site, owner, "uploadAttachment", book, 201)
		photo := b4Photo(t, "book", book)
		cover := photo.send(t, v.site, owner, "addPhoto", book, 201)
		item := v.call(t, owner, "createItem", book, itineraryItem, 201)
		for name, args := range map[string]object{
			"list_inbox":      {"book_id": book},
			"get_attachment":  {"book_id": book, "attachment_id": cover.body["id"]},
			"attach_file":     b4SDKUpload(book, imageFile),
			"add_photo":       b4SDKUpload(book, photo),
			"file_inbox_item": {"book_id": book, "attachment_id": inbox.body["id"], "version": 1, "target": b4Target("item", textField(t, item.body, "id"))},
			"remove_photo":    {"book_id": book, "attachment_id": cover.body["id"], "version": 1},
		} {
			v.tool(t, name, args, "not_found")
		}
		wantFields(t, v.call(t, owner, "getAttachment", book+"/"+textField(t, cover.body, "id"), "", 200).body, cover.body)
		b4Inbox(t, v.site, owner, book, inbox.body)
	}
	v.cleanLogs(t)
}

func TestB6SDKOwnPhotoAllowsInlineBytesWithoutSourceURL(t *testing.T) {
	v := visit(t)
	p := b4Photo(t, "day", "2026-12-01")
	p.photo = object{"origin": "own", "source_name": "雾川"}
	args := b4SDKUpload(v.book, p)
	saved := v.tool(t, "add_photo", args, "")
	expected := object{"origin": "own", "source_name": "雾川", "source_url": nil}
	wantFields(t, saved, object{"photo": expected, "role": "photo"})
	id := textField(t, saved, "id")
	v.readImages(t, id, object{"photo": expected}, 1)
	wantFields(t, v.call(t, v.peer, "getAttachment", v.book+"/"+id, "", 200).body, object{"photo": expected})
	delete(args, "data_base64")
	v.tool(t, "add_photo", args, "invalid_request")
	v.cleanLogs(t)
}

func TestB7SDKOwnPhotoNeedsBytesBeforeAnyFetch(t *testing.T) {
	v := visit(t)
	seen := tripPhotoSource(t, v)
	upload := linkedPhoto("day", planDate, "day")
	args := obj(t, upload["arguments"])
	args["origin"] = "own"
	delete(args, "source_name")
	args["book_id"] = v.book
	refusal := v.tool(t, "add_photo", args, "invalid_request")
	wantFields(t, obj(t, obj(t, refusal["error"])["details"]), object{"fields": []any{"data_base64"}})
	delete(args, "book_id")
	batch := object{"book_id": v.book, "ops": []any{
		planItem(planDate, "view", "sight", "星原", object{"kind": "exact", "start": "09:00"}),
		linkedPhoto("item", "$view", "view"), upload,
	}}
	v.tool(t, "apply_changes", batch, "invalid_request")
	rowsOf(t, v.tool(t, "get_day", object{"book_id": v.book, "date": planDate}, ""), "items", 0)
	b4Objects(t, v.site, 0)
	if seen.Load() != 0 {
		t.Fatal("own URL must invalidate the whole batch before any download")
	}

	args["data_base64"] = b4SDKUpload(v.book, b4PNG(t))["data_base64"]
	want := object{"origin": "own", "source_name": "阿树", "source_url": args["source_url"]}
	result := v.tool(t, "apply_changes", object{"book_id": v.book, "ops": []any{upload}}, "")
	saved := rowsOf(t, result, "results", 1)[0]
	v.readImages(t, textField(t, saved, "id"), object{"photo": want}, 1)
	args["book_id"] = v.book
	args["target"] = b4Target("book", v.book)
	wantFields(t, v.tool(t, "add_photo", args, ""), object{"role": "photo", "photo": want})
	if seen.Load() != 0 {
		t.Fatal("attribution URL was fetched despite inline bytes")
	}
	t.Log("own URL alone: invalid_request, no items, files or requests. Bytes plus attribution: saved on both paths, 0 requests.")
	v.cleanLogs(t)
}
