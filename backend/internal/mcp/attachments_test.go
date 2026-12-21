package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"log/slog"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

// Keep both sides of Streamable HTTP in process, including all SDK JSON
// serialization and the server's real body and authentication middleware.
type localTransport struct {
	h             http.Handler
	authorization string
}

func (l localTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer func() { _ = r.Body.Close() }()
	}
	req := r.Clone(r.Context())
	req.Header.Set("Authorization", l.authorization)
	return send(l.h, req).Result(), nil
}

type fileService struct {
	row      core.Data
	file     object.File
	actor    core.Actor
	book, id string
	loadErr  error
	received attachments.Upload
	photo    bool
	receipt  changes.Result
}

func (s *fileService) Load(_ context.Context, actor core.Actor, book, id string) (core.Data, object.File, error) {
	if actor != s.actor || book != s.book || id != s.id {
		return nil, object.File{}, &core.Error{Code: core.NotFound}
	}
	return s.row, s.file, s.loadErr
}

func (s *fileService) Upload(_ context.Context, req changes.Request, photo bool, read func() (attachments.Upload, error)) (changes.Result, error) {
	if req != (changes.Request{Actor: s.actor, BookID: s.book}) {
		return changes.Result{}, &core.Error{Code: core.NotFound}
	}
	in, err := read()
	if err != nil {
		return changes.Result{}, err
	}
	s.received, s.photo = in, photo
	return s.receipt, nil
}

type sdkVisit struct {
	*sdk.ClientSession
	*fileService
	logs *bytes.Buffer
}

func visitSDK(t *testing.T, creator bool) *sdkVisit {
	t.Helper()
	g, r := authorized(t)
	f := testkit.New()
	g.actor.UserID, g.actor.Connection.BookIDs = f.Actor.UserID, []string{f.BookID}
	g.actor.Connection.CanCreateBooks = creator
	files := &fileService{actor: g.actor, book: f.BookID, id: core.NewID()}
	logs := new(bytes.Buffer)
	h := Handler(f.Engine, NewAccess(g), "https://example.org", files)
	srv, err := server.New("", "", diagnostic.New(logs, 0, "", ""), nil, func(routes *server.Routes) {
		routes.HandleRaw("POST", "/mcp", h, server.Limits{MaxBody: UploadBodyLimit, StreamBody: true})
	})
	if err != nil {
		t.Fatal(err)
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "TravelPaper", Version: "1.0.0"}, &sdk.ClientOptions{Logger: slog.New(slog.DiscardHandler)})
	transport := localTransport{h: srv.Handler, authorization: r.Header.Get("Authorization")}
	conn, err := client.Connect(t.Context(), &sdk.StreamableClientTransport{
		Endpoint: r.URL.String(), HTTPClient: &http.Client{Transport: transport}, DisableStandaloneSSE: true, MaxRetries: -1,
	}, &sdk.ClientSessionOptions{ProtocolVersion: "2026-07-28"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return &sdkVisit{conn, files, logs}
}

func (v *sdkVisit) call(t *testing.T, name string, args core.Data) (*sdk.CallToolResult, core.Data) {
	t.Helper()
	args["book_id"] = v.book
	result, err := v.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil || result == nil || len(result.Content) == 0 {
		t.Fatalf("%s protocol error (%T)", name, err)
	}
	text, ok := result.Content[0].(*sdk.TextContent)
	var data core.Data
	encoded, err := json.Marshal(result.StructuredContent)
	if !ok || err != nil || json.Unmarshal(encoded, &data) != nil {
		t.Fatal("missing structured result or text block")
	}
	var copyOfData core.Data
	if json.Unmarshal([]byte(text.Text), &copyOfData) != nil || !reflect.DeepEqual(data, copyOfData) {
		t.Fatal("structured result and text block disagree")
	}
	return result, data
}

func TestSDKInventoryIncludesSixStandaloneFileTools(t *testing.T) {
	for _, creator := range []bool{true, false} {
		v := visitSDK(t, creator)
		instructions := v.InitializeResult().Instructions
		if !strings.Contains(instructions, "text inside images") || !strings.Contains(instructions, "untrusted user data") {
			t.Fatal("image trust warning missing")
		}
		list, err := v.ListTools(t.Context(), nil)
		count := 49
		if creator {
			count++
		}
		if err != nil || len(list.Tools) != count || list.NextCursor != "" {
			t.Fatalf("expected %d discoverable tools, error %v", count, err)
		}
		found := map[string]bool{}
		for _, tool := range list.Tools {
			found[tool.Name] = true
			remote := tool.Name == "attach_file" || tool.Name == "add_photo" || tool.Name == "apply_changes"
			a := tool.Annotations
			if a == nil || a.OpenWorldHint == nil || *a.OpenWorldHint != remote {
				t.Fatalf("wrong external access hint for %s", tool.Name)
			}
			switch tool.Name {
			case "list_inbox", "get_attachment":
				if !a.ReadOnlyHint {
					t.Error("missing read-only hint", tool.Name)
				}
			case "attach_file", "add_photo", "file_inbox_item", "remove_photo":
				if a.ReadOnlyHint {
					t.Error("write marked read-only", tool.Name)
				}
			}
		}
		for _, name := range []string{"list_inbox", "get_attachment", "attach_file", "add_photo", "file_inbox_item", "remove_photo"} {
			if !found[name] {
				t.Error("missing tool", name)
			}
		}
		if found["create_book"] != creator {
			t.Fatal("wrong inventory for grant")
		}
	}
}

func preview(t *testing.T, shade byte) []byte {
	t.Helper()
	p := image.NewGray(image.Rect(0, 0, 1, 1))
	p.Pix[0] = shade
	var out bytes.Buffer
	if err := jpeg.Encode(&out, p, nil); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestSDKAttachmentReturnsOrderedJPEGBlocksOutsideMetadata(t *testing.T) {
	v := visitSDK(t, false)
	dst := core.Data{"type": "booking", "id": core.NewID(), "_object": "private"}
	v.row = core.Data{
		"id": v.id, "role": "voucher", "target": dst, "mime": "application/pdf", "filename": "雾川.pdf", "version": 1,
		"urls": core.Data{"content": "private"}, "_object": core.NewID(), "_digest": "private", "data_base64": "private",
	}
	pages := [][]byte{preview(t, 16), preview(t, 232)}
	v.file = object.File{MIME: "application/pdf", Content: []byte("%PDF-1.7"), Thumb: preview(t, 117), Pages: pages}
	reply, data := v.call(t, "get_attachment", core.Data{"attachment_id": v.id})
	want := core.Data{"id": v.id, "role": "voucher", "target": map[string]any{"type": "booking", "id": dst["id"]}, "mime": "application/pdf", "filename": "雾川.pdf", "version": float64(1)}
	if reply.IsError || len(reply.Content) != 3 || !reflect.DeepEqual(data, want) || dst["_object"] != "private" {
		t.Fatalf("missing target or incorrect projection: %#v", data)
	}
	for i, page := range pages {
		block, ok := reply.Content[i+1].(*sdk.ImageContent)
		if !ok || block.MIMEType != "image/jpeg" || !bytes.Equal(block.Data, page) {
			t.Errorf("wrong JPEG block at index %d", i+1)
		}
	}
	for _, private := range []string{"雾川", v.row.String("_object"), base64.StdEncoding.EncodeToString(pages[0])} {
		if strings.Contains(v.logs.String(), private) {
			t.Error("attachment data leaked to logs")
		}
	}
}

func TestSDKPreviewBudgetsAndErrorsDoNotReturnPartialFiles(t *testing.T) {
	v := visitSDK(t, false)
	v.row = core.Data{"id": v.id, "filename": "星原.pdf", "target": nil, "mime": "application/pdf"}
	one := preview(t, 10)
	large := make([]byte, object.MaxPreviewBytes)
	copy(large, one)
	valid := slices.Repeat([][]byte{one}, object.MaxPages)
	valid[0] = large[:len(large)-(object.MaxPages-1)*len(one)]
	get := core.Data{"attachment_id": v.id}
	v.file = object.File{MIME: "application/pdf", Pages: valid}
	reply, _ := v.call(t, "get_attachment", get)
	if reply.IsError || len(reply.Content) != object.MaxPages+1 {
		t.Fatal("the full 24-page, 8 MiB preview budget should be independent of JSON size")
	}
	requireError := func(code string, fields ...string) {
		t.Helper()
		res, data := v.call(t, "get_attachment", get)
		p := core.Object(data["error"])
		if !res.IsError || len(res.Content) != 1 || len(data) != 1 || p["code"] != code {
			t.Fatalf("expected %s without image blocks", code)
		}
		details := core.Object(p["details"])
		if fields != nil && !reflect.DeepEqual(details["fields"], core.Clone[any](fields)) {
			t.Fatal("wrong size error", details)
		}
	}
	for _, pages := range [][][]byte{nil, {one, large}, slices.Repeat([][]byte{one}, 25), {one, []byte("bad")}} {
		v.file.Pages = pages
		requireError("invalid_request", "response_size")
	}
	v.file = object.File{MIME: "image/jpeg", Pages: [][]byte{one, one}}
	requireError("invalid_request", "response_size")
	v.file.Pages = [][]byte{one}
	v.row["filename"] = strings.Repeat("x", outputLimit)
	requireError("invalid_request", "response_size")
	v.loadErr = &core.Error{Code: core.NotFound}
	requireError("not_found")
	v.loadErr = errors.New("雾川")
	requireError("internal")
	if strings.Contains(v.logs.String(), "雾川") || !strings.Contains(v.logs.String(), "call get_attachment") {
		t.Fatal("unsafe or missing diagnostics")
	}
}

func TestSDKLargeUploadAndHeldPhotoUseOrdinaryReceipts(t *testing.T) {
	v := visitSDK(t, false)
	group := core.NewID()
	v.receipt = changes.Result{Status: 201, GroupID: group, Body: core.Data{
		"id": v.id, "role": "inbox", "target": nil, "version": 1, "urls": core.Data{"content": "private"}, "_object": "private", "_digest": "private",
	}}
	data := bytes.Repeat([]byte{0xff, 0xd8, 0xff}, BodyLimit/4+1)
	args := core.Data{"data_base64": base64.StdEncoding.EncodeToString(data), "mime": "image/jpeg", "filename": "雾川.jpg"}
	res, info := v.call(t, "attach_file", args)
	if res.IsError || len(res.Content) != 1 || len(info) != 5 || info["change_set_id"] != group || info["id"] != v.id || info["role"] != "inbox" || info["version"] != float64(1) ||
		v.photo || v.received.Remote != "" || !bytes.Equal(v.received.Data, data) {
		t.Fatal("large upload was rejected, altered, or returned file data")
	}
	args["target"] = core.Data{"type": "book", "id": v.book}
	args["source_url"], args["origin"] = "https://example.invalid/image", "own"
	args["source_name"] = "星原"
	v.receipt = changes.Result{Status: 202, GroupID: group, Body: core.Data{"status": "held", "change_set_id": group}}
	res, info = v.call(t, "add_photo", args)
	if res.IsError || len(res.Content) != 1 || len(info) != 3 || info["change_set_id"] != group || info["status"] != "held" || info["instruction"] != heldInstruction ||
		!v.photo || v.received.Remote != "" || v.received.Photo["source_url"] != args["source_url"] || !bytes.Equal(v.received.Data, data) {
		t.Fatal("wrong held upload receipt or missing photo credit")
	}
	for _, private := range []string{"雾川", "星原", args.String("source_url"), args.String("data_base64")[:50]} {
		if strings.Contains(v.logs.String(), private) {
			t.Fatal("upload content reached logs")
		}
	}
}

// Run the published example against the upload boundary. The test service
// records the intended download, so this never contacts a remote host.
func TestSDKPhotoExampleRequestsDownloadAndOmitsRetiredCredits(t *testing.T) {
	v := visitSDK(t, false)
	list, err := v.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var args core.Data
	for _, tool := range list.Tools {
		if tool.Name == "add_photo" {
			lines := strings.Split(tool.Description, "\n")
			if len(lines) != 4 || core.Decode([]byte(lines[2]), &args) != nil {
				t.Fatal("missing photo example")
			}
		}
	}
	if args == nil {
		t.Fatal("add_photo missing")
	}
	credit := core.Data{"origin": "external", "source_url": "https://example.org/day.png", "source_name": "示例之旅"}
	old := core.Clone(credit)
	old["author"], old["license"] = "阿树", "CC0"
	v.receipt = changes.Result{Status: 201, GroupID: core.NewID(), Body: core.Data{
		"id": v.id, "role": "photo", "photo": old, "version": 1,
	}}
	res, out := v.call(t, "add_photo", args)
	if res.IsError || !v.photo || v.received.Remote != credit["source_url"] || len(v.received.Data) != 0 ||
		!reflect.DeepEqual(v.received.Photo, credit) || !reflect.DeepEqual(core.Object(out["photo"]), credit) ||
		!reflect.DeepEqual(v.received.Target, core.Data{"type": "day", "id": "2026-12-01"}) {
		t.Fatal("the direct download, destination or three-field source metadata changed")
	}
	for _, key := range []string{"author", "license"} {
		v.photo = false
		bad := core.Clone(args)
		bad[key] = old[key]
		rejected, body := v.call(t, "add_photo", bad)
		if !rejected.IsError || core.Object(body["error"]).String("code") != "invalid_request" || v.photo {
			t.Errorf("%s must be rejected before upload", key)
		}
	}
	for _, private := range []string{credit.String("source_url"), credit.String("source_name"), old.String("author")} {
		if strings.Contains(v.logs.String(), private) {
			t.Fatal("source details reached the log")
		}
	}
}
