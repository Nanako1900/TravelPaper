package catalog_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image/jpeg"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/mcp/catalog"
)

// Keep the production service's access checks, image processing, integrity
// checks and book transactions. Only object storage and its registry are fake.
type memoryFiles struct {
	*testkit.Fixture
	blobs map[string][]byte
}

func testFiles(f *testkit.Fixture) attachments.Transfer {
	store := &memoryFiles{f, map[string][]byte{}}
	f.Engine = changes.NewWithRepository(store)
	return attachments.New(f.Engine, store, slog.New(slog.DiscardHandler))
}

func (m *memoryFiles) Put(_ context.Context, key string, b []byte) error {
	m.blobs[key] = b
	return nil
}

func (m *memoryFiles) Get(_ context.Context, key string) ([]byte, error) {
	return m.blobs[key], nil
}

func (m *memoryFiles) Delete(_ context.Context, key string) error {
	delete(m.blobs, key)
	return nil
}

func (*memoryFiles) Stage(context.Context, string, string, string, time.Time) error { return nil }
func (*memoryFiles) Finish(context.Context, string, func(context.Context, string) error) error {
	return nil
}
func (*memoryFiles) Sweep(context.Context, time.Time, func(context.Context, string) error) (int64, error) {
	return 0, nil
}

func target(kind, id string) core.Data { return core.Data{"type": kind, "id": id} }

func fileInput() core.Data {
	return core.Data{
		"filename": "雾川.png", "mime": "image/png", "taken_at": "2026-12-28T08:00:00Z",
		"data_base64": "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAAEElEQVR4nGJSNPcFBAAA//8BKgComugPjwAAAABJRU5ErkJggg==",
	}
}

func photoInput() core.Data {
	args := fileInput()
	args["target"] = target("day", first)
	args["source_url"] = "https://example.invalid/file.png"
	args["source_name"], args["origin"], args["author"], args["license"] = "星原", "external", "小禾", "CC0"
	return args
}

func onlyMetadata(t *testing.T, d core.Data, role, visibility string) {
	t.Helper()
	for _, field := range []string{"urls", "_object", "_digest", "data_base64"} {
		if _, exists := d[field]; exists {
			t.Errorf("unexpected %s in attachment response", field)
		}
	}
	_, hasTarget := d["target"]
	if !hasTarget || d["role"] != role || d["visibility"] != visibility || !core.ValidID(d.String("id")) ||
		d["filename"] != "雾川.png" || d["taken_at"] != "2026-12-28T08:00:00Z" {
		t.Fatalf("missing attachment metadata: %#v", d)
	}
}

func TestPrivateInboxPaginationAndReceiptAccess(t *testing.T) {
	f := newTrip()
	firstFile := f.ok(t, "attach_file", fileInput(), 201)
	onlyMetadata(t, firstFile, "inbox", "private")
	f.Now = f.Now.Add(time.Minute)
	other := body(f.call(t, f.peer, "attach_file", fileInput(), 201))
	f.Now = f.Now.Add(time.Minute)
	secondFile := f.ok(t, "attach_file", fileInput(), 201)
	start := f.ok(t, "list_inbox", core.Data{"limit": 1}, 200)
	row := rows(t, start, "items", 1)[0]
	if !reflect.DeepEqual(row, secondFile) || start["next_cursor"] != secondFile["id"] {
		t.Fatal("wrong inbox order, projection or cursor")
	}
	end := f.ok(t, "list_inbox", core.Data{"cursor": start["next_cursor"], "limit": 1}, 200)
	if !reflect.DeepEqual(rows(t, end, "items", 1)[0], firstFile) || end["next_cursor"] != nil {
		t.Fatal("invisible inbox item affected the next page")
	}
	f.refused(t, f.me, "list_inbox", core.Data{"cursor": other["id"]}, core.InvalidRequest)
	get := core.Data{"attachment_id": firstFile["id"]}
	f.refused(t, f.peer, "get_attachment", get, core.NotFound)
	personal := f.ok(t, "add_expense", core.Data{"amount": cost(20), "split": core.Data{"mode": "personal", "parts": []any{}}}, 201)
	file := core.Data{"attachment_id": firstFile["id"], "version": 1, "target": target("expense", personal.String("id"))}
	f.refused(t, f.peer, "file_inbox_item", file, core.NotFound)
	receipt := f.ok(t, "file_inbox_item", file, 200)
	onlyMetadata(t, receipt, "receipt", "private")
	number(t, receipt, "version", 2)
	requireCurrent(t, f.refused(t, f.me, "file_inbox_item", file, core.VersionConflict), receipt, 2)
	f.refused(t, f.peer, "get_attachment", get, core.NotFound)
	f.refused(t, f.me, "remove_photo", core.Data{"attachment_id": firstFile["id"], "version": 2}, core.NotFound)
	if !reflect.DeepEqual(f.ok(t, "get_attachment", get, 200), receipt) {
		t.Fatal("wrong receipt target or metadata")
	}
}

func TestReadExpenseFileAndUndoSameGroup(t *testing.T) {
	f := newTrip()
	upload := f.call(t, f.me, "attach_file", fileInput(), 201)
	inbox := body(upload)
	f.ok(t, "describe_change", core.Data{"summary": "雾川"}, 200)
	get := core.Data{"attachment_id": inbox["id"]}
	read, err := catalog.Call(t.Context(), f.Engine, f.files, f.me, "get_attachment", f.args("get_attachment", get))
	if err != nil || read.GroupID != "" || len(read.Pages) != 1 || !reflect.DeepEqual(body(read.Result), inbox) {
		t.Fatal("missing private image or incorrect metadata", err)
	}
	if _, err = jpeg.Decode(bytes.NewReader(read.Pages[0])); err != nil {
		t.Fatal(err)
	}
	expense := f.call(t, f.me, "add_expense", core.Data{"amount": cost(100)}, 201)
	id := body(expense).String("id")
	filed := f.call(t, f.me, "file_inbox_item", core.Data{
		"attachment_id": inbox["id"], "version": 1, "target": target("expense", id),
	}, 200)
	if filed.GroupID != expense.GroupID || filed.GroupID == upload.GroupID || len(f.Image.Groups[filed.GroupID].Ops) != 2 {
		t.Fatal("expense and receipt were not grouped together")
	}
	rows(t, f.ok(t, "list_inbox", nil, 200), "items", 0)
	receipt := body(f.call(t, f.peer, "get_attachment", get, 200))
	onlyMetadata(t, receipt, "receipt", "book")
	if dst := core.Object(receipt["target"]); dst["type"] != "expense" || dst["id"] != id || !reflect.DeepEqual(body(filed), receipt) {
		t.Fatal("wrong receipt destination")
	}
	undo := f.ok(t, "undo_change", core.Data{"change_set_id": filed.GroupID}, 200)
	for _, result := range rows(t, undo, "results", 2) {
		if result["outcome"] != "reverted" {
			t.Fatal(result)
		}
	}
	if rows(t, f.ok(t, "list_inbox", nil, 200), "items", 1)[0]["id"] != inbox["id"] {
		t.Fatal("undo did not restore the uploaded file")
	}
	rows(t, f.ok(t, "list_expenses", nil, 200), "items", 0)
	f.refused(t, f.peer, "get_attachment", get, core.NotFound)
}

func TestInlinePhotoCreditRemovalAndHeldVisibility(t *testing.T) {
	f := newTrip()
	args := photoInput()
	photo := f.ok(t, "add_photo", args, 201)
	onlyMetadata(t, photo, "photo", "book")
	credit := core.Object(photo["photo"])
	for _, key := range []string{"author", "source_name", "license", "source_url", "origin"} {
		if credit[key] != args[key] {
			t.Fatal("missing photo attribution", key)
		}
	}
	get := core.Data{"attachment_id": photo["id"]}
	remove := core.Data{"attachment_id": photo["id"], "version": 2}
	requireCurrent(t, f.refused(t, f.peer, "remove_photo", remove, core.VersionConflict), photo, 1)
	remove["version"] = 1
	f.me.Connection.HoldChanges = true
	held := f.call(t, f.me, "remove_photo", remove, 202)
	secondPhoto := f.call(t, f.me, "add_photo", args, 202)
	secondFile := f.call(t, f.me, "attach_file", fileInput(), 202)
	for _, r := range []changes.Result{held, secondPhoto, secondFile} {
		if d := body(r); len(d) != 2 || d["status"] != "held" || d["change_set_id"] != held.GroupID || r.GroupID != held.GroupID {
			t.Fatal("pending write exposed provisional data or split a group", d)
		}
	}
	rows(t, f.ok(t, "list_inbox", nil, 200), "items", 0)
	if !reflect.DeepEqual(body(f.call(t, f.peer, "get_attachment", get, 200)), photo) {
		t.Fatal("held photo deletion was applied")
	}
	deleted := body(f.call(t, f.peer, "remove_photo", remove, 204))
	number(t, deleted, "version", 2)
	if !deleted.Bool("deleted") || deleted["id"] != photo["id"] {
		t.Fatal(deleted)
	}
	f.refused(t, f.me, "get_attachment", get, core.NotFound)
}

func TestPrimaryPhotoMustBelongToThatItemOrDate(t *testing.T) {
	f := newTrip()
	item := f.ok(t, "add_item", addItem(), 201)
	other := f.ok(t, "add_item", addItem(), 201)
	photo := photoInput()
	photo["target"] = target("item", item.String("id"))
	cover := f.ok(t, "add_photo", photo, 201)
	day := f.ok(t, "add_photo", photoInput(), 201)
	file := fileInput()
	file["target"] = photo["target"]
	voucher := f.ok(t, "attach_file", file, 201)
	edit := core.Data{"item_id": item["id"], "version": 1, "cover_photo_id": cover["id"]}
	set := core.Data{"date": first, "version": 0, "photo_id": day["id"]}
	for _, tc := range []struct {
		tool, key string
		base      core.Data
		value     any
	}{
		{"update_item", "item_id", edit, other["id"]},
		{"update_item", "cover_photo_id", edit, voucher["id"]},
		{"set_day", "date", set, second},
	} {
		bad := maps.Clone(tc.base)
		bad[tc.key] = tc.value
		f.refused(t, f.me, tc.tool, bad, core.NotFound)
		f.refused(t, f.me, "apply_changes", ops(op(tc.tool, bad)), core.NotFound)
	}
	if f.ok(t, "update_item", edit, 200)["cover_photo_id"] != cover["id"] ||
		f.ok(t, "set_day", set, 200)["photo_id"] != day["id"] {
		t.Fatal("valid photos were not selected")
	}
}

func TestDirectVoucherAndHeldFilingRespectTargetAndReader(t *testing.T) {
	f := newTrip()
	booking := f.ok(t, "upsert_booking", core.Data{"title": "星原"}, 201)
	dst := target("booking", booking.String("id"))
	input := fileInput()
	input["target"] = dst
	voucher := f.ok(t, "attach_file", input, 201)
	onlyMetadata(t, voucher, "voucher", "book")
	reader := core.Clone(f.peer)
	reader.Connection.Write = false
	view := body(f.call(t, reader, "get_attachment", core.Data{"attachment_id": voucher["id"]}, 200))
	if !maps.Equal(core.Object(view["target"]), dst) || !reflect.DeepEqual(view, voucher) {
		t.Fatal("direct upload was not visible on the booking")
	}
	input["mime"] = "image/jpeg"
	if p := f.refused(t, f.me, "attach_file", input, core.InvalidRequest); !slices.Equal(p.Fields, []string{"mime"}) {
		t.Fatal("file service did not receive the declared MIME type", p.Fields)
	}
	upload := f.ok(t, "attach_file", fileInput(), 201)
	f.me.Connection.HoldChanges = true
	args := core.Data{"attachment_id": upload["id"], "target": dst, "version": 1}
	proposal := f.call(t, f.me, "file_inbox_item", args, 202)
	if held := body(proposal); len(held) != 2 || held["status"] != "held" || held["change_set_id"] != proposal.GroupID {
		t.Fatal("pending filing exposed the target", held)
	}
	pending := rows(t, f.ok(t, "list_inbox", nil, 200), "items", 1)[0]
	if !reflect.DeepEqual(pending, upload) {
		t.Fatal("inbox changed before approval")
	}
	f.refused(t, reader, "get_attachment", core.Data{"attachment_id": upload["id"]}, core.NotFound)
}

type uploadProbe struct {
	attachments.Transfer
	request changes.Request
	photo   bool
	data    attachments.Upload
}

func (p *uploadProbe) Upload(_ context.Context, req changes.Request, photo bool, read func() (attachments.Upload, error)) (changes.Result, error) {
	p.request, p.photo = req, photo
	var err error
	p.data, err = read()
	return changes.Result{Status: 201, Body: core.Data{"id": core.NewID()}}, err
}

func TestUploadSeparatesRemoteAndAttribution(t *testing.T) {
	f := newTrip()
	for _, name := range []string{"attach_file", "add_photo"} {
		for _, remote := range []bool{true, false} {
			probe := &uploadProbe{}
			args := f.examples()[name]
			const src = "https://example.invalid/file.png"
			if remote {
				delete(args, "data_base64")
				args["source_url"] = src
			}
			if name == "attach_file" {
				args["target"] = target("booking", core.NewID())
			}
			_, err := catalog.Call(t.Context(), f.Engine, probe, f.me, name, f.args(name, args))
			in := probe.data
			if err != nil || probe.request != (changes.Request{Actor: f.me, BookID: f.BookID}) || probe.photo != (name == "add_photo") ||
				in.Declared != args["mime"] || in.Filename != args["filename"] || in.TakenAt != args["taken_at"] || !maps.Equal(in.Target, core.Object(args["target"])) {
				t.Fatalf("%s upload did not preserve request fields: %v", name, err)
			}
			if name == "add_photo" && (len(in.Photo) != 5 || in.Photo["source_url"] != src) || name == "attach_file" && in.Photo != nil {
				t.Fatal("wrong attribution")
			}
			if remote {
				if in.Remote != src || in.Data != nil {
					t.Fatal("missing remote fetch or unexpected inline data")
				}
			} else if in.Remote != "" || base64.StdEncoding.EncodeToString(in.Data) != args["data_base64"] {
				t.Fatal("inline upload triggered a fetch or corrupted the bytes")
			}
		}
	}
}

func TestUploadRejectsInvalidEncodingsAndDecodedOverflow(t *testing.T) {
	f := newTrip()
	for _, text := range []string{"", "YQ", "YQ=\r=", "YQ==\n", "+x==", "_w==", "%%%=", "YQ==YQ=="} {
		input := fileInput()
		input["data_base64"] = text
		if problem := f.refused(t, f.me, "attach_file", input, core.InvalidRequest); !slices.Equal(problem.Fields, []string{"data_base64"}) {
			t.Fatal(problem.Fields)
		}
	}
	// The largest valid encoding and a one-byte overflow use the same
	// number of characters. A length check on the string alone is inadequate.
	input := f.args("attach_file", fileInput())
	limit := base64.StdEncoding.EncodedLen(object.MaxFileBytes)
	probe := &uploadProbe{}
	input["data_base64"] = strings.Repeat("A", limit-1) + "="
	if _, err := catalog.Call(t.Context(), f.Engine, probe, f.me, "attach_file", input); err != nil || len(probe.data.Data) != object.MaxFileBytes {
		t.Fatal("valid maximum upload refused", err)
	}
	input["data_base64"] = strings.Repeat("A", limit)
	if _, err := catalog.Call(t.Context(), f.Engine, probe, f.me, "attach_file", input); !errors.Is(err, core.ErrTooLarge) || probe.data.Data != nil {
		t.Fatal("decoded size limit not enforced", err)
	}
}

func TestOwnPhotoRecordsTheUploaderNameBeforeSharingWithPeers(t *testing.T) {
	f := newTrip()
	args := fileInput()
	args["target"] = target("day", first)
	args["origin"] = "own"
	photo := f.ok(t, "add_photo", args, 201)
	want := core.Data{"origin": "own", "source_name": "阿树", "author": "阿树", "license": nil, "source_url": nil}
	if !reflect.DeepEqual(core.Object(photo["photo"]), want) {
		t.Fatalf("wrong credit: %v", photo["photo"])
	}
	read := body(f.call(t, f.peer, "get_attachment", core.Data{"attachment_id": photo["id"]}, 200))
	if !reflect.DeepEqual(core.Object(read["photo"]), want) {
		t.Fatalf("peer received different credit: %v", read["photo"])
	}
}
