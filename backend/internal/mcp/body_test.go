package mcp

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

const uploadRPC = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"attach_file","arguments":{"data_base64":"AAAA"}}}`

func TestOnlyOneUnambiguousUploadCanUseExtraSpace(t *testing.T) {
	for _, edit := range []struct{ old, replacement string }{
		{`"id":1`, `"id":"1"`},
		{`"params":{`, `"params":{"_meta":{"progressToken":"1","list":[true,null]},`},
		{`"data_base64"`, `"data_\u0062ase64"`},
		{"attach_file", "add_photo"},
	} {
		if !inlineUpload([]byte(strings.Replace(uploadRPC, edit.old, edit.replacement, 1))) {
			t.Errorf("unexpected rejection: %s", edit.replacement)
		}
	}
	for _, edit := range []struct{ old, replacement string }{
		{uploadRPC, "[" + uploadRPC + "]"},
		{uploadRPC, "[" + uploadRPC + "," + uploadRPC + "]"},
		{uploadRPC, uploadRPC + uploadRPC},
		{uploadRPC, uploadRPC + " trailing"},
		{`"jsonrpc":"2.0"`, `"jsonrpc":"1.0"`},
		{`"id":1,`, ``},
		{`"id":1`, `"id":null`},
		{`"method":`, `"method":"tools/list","method":`},
		{`"method":`, `"method":"tools/list","Method":`},
		{`"method":`, `"method":"tools/list","metho\u0064":`},
		{`"params":`, `"params":{},"params":`},
		{`"params":`, `"Params":{},"params":`},
		{"tools/call", "tools/list"},
		{"attach_file", "apply_changes"},
		{"attach_file", "get_attachment"},
		{`"name":`, `"name":"get_book","name":`},
		{`"name":`, `"NAME":"get_book","name":`},
		{`"arguments":`, `"arguments":{},"arguments":`},
		{`"data_base64":`, `"data_base64":"AAAA","data_\u0062ase64":`},
		{`"data_base64":`, `"target":{"type":"expense","type":"booking"},"data_base64":`},
		{`"data_base64":"AAAA"`, `"target":{"data_base64":"AAAA"}`},
		{`"data_base64":"AAAA"`, `"source_url":"https://example.invalid"`},
		{`"data_base64":"AAAA"`, `"data_base64":["AAAA"]`},
		{`"AAAA"`, `""`},
		{`"AAAA"`, `"AAA"`},
		{`"AAAA"`, `"A==="`},
		{`"AAAA"`, `null`},
		{`"AAAA"`, `"AAAA","x":` + strings.Repeat("[", 33) + strings.Repeat("]", 33)},
		{`"id":1`, `"id":` + string([]byte{'"', 255, '"'})},
	} {
		if inlineUpload([]byte(strings.Replace(uploadRPC, edit.old, edit.replacement, 1))) {
			t.Errorf("ambiguous or non-upload envelope accepted: %q", edit.replacement)
		}
	}
}

func bodyRequest(t *testing.T, payload string, length int64) *http.Request {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), "POST", "https://example.org/mcp", strings.NewReader(payload))
	r.ContentLength = length
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("MCP-Protocol-Version", "2025-11-25")
	return r
}

func requireTooLarge(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	cache, _, _ := strings.Cut(w.Header().Get("Cache-Control"), ",")
	if w.Code != 413 || w.Header().Get("Content-Type") != "application/json" || cache != "no-store" ||
		w.Body.String() != `{"error":{"code":"payload_too_large","message":"request body too large","details":{"fields":["body"]}}}` {
		t.Errorf("expected safe 413, got %d with %d bytes", w.Code, w.Body.Len())
	}
}

func TestBodyLimitsUseActualBytesAndCountEverythingExceptData(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(w, r.Body); err != nil {
			t.Error(err)
		}
	})
	h := boundedRequests(next)
	two := strings.Repeat(" ", BodyLimit)
	ordinary := strings.Replace(uploadRPC, "attach_file", "get_book", 1)
	ordinary += two[:BodyLimit-len(ordinary)]
	withData := uploadRPC + two[:BodyLimit-len(uploadRPC)+4]
	for _, raw := range []string{ordinary, withData} {
		for _, length := range []int64{int64(len(raw)), -1, 0, 1} {
			if got := send(h, bodyRequest(t, raw, length)); got.Code != 200 || got.Body.String() != raw {
				t.Fatalf("valid request altered at length %d", length)
			}
			requireTooLarge(t, send(h, bodyRequest(t, raw+" ", length)))
		}
	}
	for _, payload := range []string{
		uploadRPC + two,
		strings.Replace(uploadRPC, `"arguments":{`, `"arguments":{"filename":"`+strings.Repeat("a", BodyLimit)+`",`, 1),
		strings.Replace(uploadRPC, `"arguments":`, `"_meta":{"data_base64":"`+strings.Repeat("a", BodyLimit)+`"},"arguments":`, 1),
		"[" + withData + "]",
		strings.Replace(withData, `"name":`, `"name":"list_books","name":`, 1),
	} {
		requireTooLarge(t, send(h, bodyRequest(t, payload, -1)))
	}
}

func TestUploadBudgetIncludesFramingAndExactDecodedBytes(t *testing.T) {
	if BodyLimit != 2<<20 || UploadBodyLimit != 28<<20 {
		t.Fatal("unexpected JSON-RPC budgets")
	}
	h := boundedRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, err := io.Copy(io.Discard, r.Body)
		if err != nil || n != UploadBodyLimit {
			t.Error("wrong upload length", n, err)
		}
		w.WriteHeader(204)
	}))
	encoded := base64.StdEncoding.EncodedLen(object.MaxFileBytes)
	raw := strings.Replace(uploadRPC, "AAAA", strings.Repeat("A", encoded-1)+"=", 1)
	raw += strings.Repeat(" ", UploadBodyLimit-len(raw))
	if w := send(h, bodyRequest(t, raw, -1)); w.Code != 204 {
		t.Fatal("full body budget refused", w.Code)
	}
	requireTooLarge(t, send(h, bodyRequest(t, strings.Replace(raw, "=", "A", 1), int64(len(raw)))))
	requireTooLarge(t, send(h, bodyRequest(t, raw+" ", -1)))
	requireTooLarge(t, send(h, bodyRequest(t, "", UploadBodyLimit+1)))
}

func TestRequestSizeErrorsAndQuotaBeforeReadingBody(t *testing.T) {
	g, original := authorized(t)
	access := NewAccess(g)
	now := time.Now()
	access.now = func() time.Time { return now }
	h := Handler(testkit.New().Engine, access, "https://example.org", nil)
	q := bodyRequest(t, "", -1)
	// The SDK must never receive a MaxBytesError as a generic stream error.
	q.Body = http.MaxBytesReader(nil, io.NopCloser(strings.NewReader(uploadRPC)), 8)
	if got := send(h, q); got.Code != 401 {
		t.Fatal("unauthenticated body processed")
	}
	q.Header.Set("Authorization", original.Header.Get("Authorization"))
	requireTooLarge(t, send(h, q))
	r := bodyRequest(t, "", BodyLimit+1)
	r.Header.Set("Authorization", original.Header.Get("Authorization"))
	r.Body = io.NopCloser(iotest.ErrReader(&http.MaxBytesError{Limit: UploadBodyLimit}))
	requireTooLarge(t, send(h, r))
	r.Body = io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF))
	if got := send(h, r); got.Code != 400 || !strings.Contains(got.Body.String(), "invalid_request") {
		t.Fatal("wrong read error")
	}
	for range requestsPerMinute - 3 {
		if !access.allow(g.actor.AIConnectionID) {
			t.Fatal("incorrect quota")
		}
	}
	if got := send(h, r); got.Code != 429 || got.Header().Get("Retry-After") != "60" || !strings.Contains(got.Body.String(), "rate_limited") {
		t.Fatal("quota did not run before body handling")
	}
}

func TestLargeUploadSlotsStayBoundedUntilCompletion(t *testing.T) {
	entered, release := make(chan struct{}, 2), make(chan struct{})
	block := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test") == "wait" {
			entered <- struct{}{}
			<-release
		}
		w.WriteHeader(204)
	})
	h := boundedRequests(block)
	raw := uploadRPC + strings.Repeat(" ", BodyLimit-len(uploadRPC)+1)
	done := make(chan int, 2)
	for _, length := range []int64{int64(len(raw)), -1} {
		r := bodyRequest(t, raw, length)
		r.Header.Set("X-Test", "wait")
		go func() { done <- send(h, r).Code }()
		select {
		case <-entered:
		case code := <-done:
			close(release)
			t.Fatal("limited before two uploads", code)
		case <-time.After(10 * time.Second):
			close(release)
			t.Fatal("request did not reach handler")
		}
	}
	full := send(h, bodyRequest(t, raw, -1))
	short := send(h, bodyRequest(t, uploadRPC, -1))
	close(release)
	if full.Code != 429 || full.Header().Get("Retry-After") != "1" || !strings.Contains(full.Body.String(), "rate_limited") || short.Code != 204 {
		t.Fatal("concurrent uploads were unbounded or blocked small requests")
	}
	for range 2 {
		if code := <-done; code != 204 {
			t.Error(code)
		}
	}
	if got := send(h, bodyRequest(t, raw, -1)); got.Code != 204 {
		t.Fatal("slot not released")
	}
}

func TestChunkedUploadReachesSDKAndUsesGrantQuota(t *testing.T) {
	g, original := authorized(t)
	access := NewAccess(g)
	f := testkit.New()
	files := &fileService{actor: g.actor, book: f.BookID, receipt: changes.Result{Status: 201, Body: core.Data{"id": core.NewID()}}}
	h := Handler(f.Engine, access, "https://example.org", files)
	raw := strings.Replace(uploadRPC, `"AAAA"`, `"`+strings.Repeat("A", BodyLimit)+`","filename":"雾川.jpg","mime":"image/jpeg","book_id":"`+f.BookID+`"`, 1)
	request := func(body string) *httptest.ResponseRecorder {
		r := bodyRequest(t, body, -1)
		r.Header.Set("Authorization", original.Header.Get("Authorization"))
		return send(h, r)
	}
	requireTooLarge(t, request(strings.Replace(raw, "attach_file", "get_rules", 1)))
	requireTooLarge(t, request("["+raw+"]"))
	if w := request(raw); w.Code != 200 || !strings.Contains(w.Body.String(), "structuredContent") || len(files.received.Data) != 3*BodyLimit/4 {
		t.Fatal("chunked upload did not reach the file service", w.Code)
	}
	for range requestsPerMinute - 3 {
		if !access.allow(g.actor.AIConnectionID) {
			t.Fatal("request charged twice")
		}
	}
	if w := request(raw); w.Code != 429 || w.Header().Get("Retry-After") != "60" {
		t.Fatal("upload bypassed quota")
	}
}
