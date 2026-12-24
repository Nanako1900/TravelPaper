//go:build integration

package contract_test

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"image/jpeg"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/config"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/feedback"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
	"github.com/google/uuid"
)

const feedbackBody = `{"text":"示例之旅的按钮被遮住了","category":"bug","page_type":"today","module":"today.next_stop","point":{"x":0,"y":1000},"platform":"web","client_version":"0123456789ab","build":null,"os_version":"unknown","theme":"dark","font_size":"large","online":true,"recent_error":{"code":"internal","path_template":"/api/v1/books/{book_id}","request_id":"0123456789abcdef0123456789abcdef"}}`

func feedbackSite(t *testing.T, cfg *config.Feedback) (*site, browser, browser) {
	t.Helper()
	cfg.Owners = map[string]bool{}
	s := newSite(t, config.Config{AuthMode: "dev", SessionSecret: rand.Text() + rand.Text(), PublicURL: "http://127.0.0.1:8080", App: nativeSettings(), Feedback: cfg})
	owner := s.login(t, "示例站长")
	cfg.Owners[textField(t, s.call(t, owner, "getMe", "", "", 200).body, "id")] = true
	return s, s.login(t, "示例同行人"), owner
}

func feedbackKey(at time.Time) string { return fmt.Sprintf("fb1.%d.%s", at.Unix(), uuid.NewString()) }

func submitRequest(t *testing.T, s *site, b browser, key, payload string, images ...[]byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	part := func(name, media string, data []byte) {
		w, err := form.CreatePart(textproto.MIMEHeader{"Content-Disposition": {`form-data; name="` + name + `"; filename="test"`}, "Content-Type": {media}})
		testdb.Require(t, err)
		_, err = w.Write(data)
		testdb.Require(t, err)
	}
	part("payload", "application/json", []byte(payload))
	for _, img := range images {
		part("screenshot", "image/jpeg", img)
	}
	testdb.Require(t, form.Close())
	r := s.request(t, b, "submitFeedback", "", buf.String(), "Idempotency-Key", key)
	r.Header.Set("Content-Type", form.FormDataContentType())
	return r
}

func sendFeedback(t *testing.T, s *site, r *http.Request, status int) reply {
	t.Helper()
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
	return s.check(t, "submitFeedback", w, status)
}

func submitOne(t *testing.T, s *site, b browser) string {
	t.Helper()
	return textField(t, sendFeedback(t, s, submitRequest(t, s, b, feedbackKey(time.Now()), feedbackBody), 201).body, "id")
}

func patchOwner(t *testing.T, s *site, b browser, id string, v int, body string, want int) object {
	t.Helper()
	return s.call(t, b, "patchOwnerFeedback", id, body, want, "If-Match", fmt.Sprintf(`"%d"`, v)).body
}

func TestFeedbackReplayQuotaAndErase(t *testing.T) {
	s, me, owner := feedbackSite(t, &config.Feedback{})
	camera := b4CameraJPEG(t)
	key := feedbackKey(time.Now().Add(-48 * time.Hour))
	req := func() *http.Request { return submitRequest(t, s, me, key, feedbackBody, camera) }
	// Independent multipart boundaries, one database receipt.
	var wg sync.WaitGroup
	results := make([]*httptest.ResponseRecorder, 3)
	for i := range results {
		r := req()
		results[i] = httptest.NewRecorder()
		wg.Go(func() { s.handler.ServeHTTP(results[i], r) })
	}
	wg.Wait()
	id := textField(t, s.check(t, "submitFeedback", results[0], 201).body, "id")
	for _, w := range results[1:] {
		if textField(t, s.check(t, "submitFeedback", w, 201).body, "id") != id {
			t.Fatal("duplicate created")
		}
	}
	sendFeedback(t, s, submitRequest(t, s, me, key, strings.ReplaceAll(feedbackBody, "bug", "feature"), camera), 422)
	sendFeedback(t, s, submitRequest(t, s, me, key, feedbackBody), 422)
	s.call(t, me, "feedbackScreenshot", id, "", 404)
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, s.request(t, owner, "feedbackScreenshot", id, ""))
	s.check(t, "feedbackScreenshot", w, 200)
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(w.Body.Bytes()))
	if err != nil || cfg.Width != 320 || cfg.Height != 640 || bytes.Contains(w.Body.Bytes(), []byte("Exif")) || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("unsafe image")
	}
	for range 4 {
		submitOne(t, s, me)
	}
	sendFeedback(t, s, req(), 201)
	s.call(t, me, "deleteMyFeedback", id, "", 204)
	sendFeedback(t, s, req(), 410)
	if sendFeedback(t, s, submitRequest(t, s, me, feedbackKey(time.Now()), feedbackBody), 429).header.Get("Retry-After") == "" {
		t.Fatal("retry delay missing")
	}
	s.call(t, owner, "feedbackScreenshot", id, "", 404)
	s.call(t, owner, "getOwnerFeedback", id, "", 404)
	s.call(t, me, "getMyFeedback", id, "", 404)
	rowsOf(t, s.call(t, me, "listMyFeedback", "", "", 200).body, "items", 4)
	var retained bool
	testdb.Require(t, s.pool.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM tp_feedback_images) OR
 EXISTS (SELECT 1 FROM tp_feedback_events WHERE feedback_id=$1) OR
 EXISTS (SELECT 1 FROM tp_feedback_keys WHERE feedback_id IS NULL AND request_hash IS NOT NULL)`, id).Scan(&retained))
	if retained {
		t.Fatal("withdrawn data retained")
	}
	if strings.Contains(s.logs.String(), "示例") || strings.Contains(s.logs.String(), key) {
		t.Fatal("private data logged")
	}
}

func TestFeedbackValidation(t *testing.T) {
	s, me, _ := feedbackSite(t, &config.Feedback{})
	key := feedbackKey(time.Now())
	for _, change := range [][2]string{
		{`"text":`, `"title":"示例之旅","text":`}, {`"text":`, `"text":"", "text":`}, {"示例之旅的按钮被遮住了", "  "}, {"示例之旅的按钮被遮住了", strings.Repeat("文", 2001)},
		{"today.next_stop", "today.unknown"}, {"today.next_stop", "ledger.settle"}, {"1000", "1001"}, {`"x":0`, `"x":0.5`},
		{`"x":0`, `"x":0,"url":"private"`}, {"dark", "blue"}, {"large", "tiny"}, {"unknown", "device"}, {"bug", "other"}, {"web", "ios"},
		{"{book_id}", core.NewID()}, {"internal", "forbidden"}, {"0123456789abcdef0123456789abcdef", "hello"}, {`"online":true`, `"online":1`},
	} {
		sendFeedback(t, s, submitRequest(t, s, me, key, strings.Replace(feedbackBody, change[0], change[1], 1)), 400)
	}
	for _, k := range []string{"", "bad", feedbackKey(time.Now().Add(time.Hour))} {
		sendFeedback(t, s, submitRequest(t, s, me, k, feedbackBody), 400)
	}
	sendFeedback(t, s, submitRequest(t, s, me, feedbackKey(time.Now().Add(-91*24*time.Hour)), feedbackBody), 422)
	sendFeedback(t, s, submitRequest(t, s, me, key, feedbackBody, []byte("%PDF")), 400)
	sendFeedback(t, s, submitRequest(t, s, me, key, feedbackBody, b4CameraJPEG(t), b4CameraJPEG(t)), 400)
	sendFeedback(t, s, submitRequest(t, s, me, key, feedbackBody, make([]byte, feedback.ImageLimit+1)), 413)
	rowsOf(t, s.call(t, me, "listMyFeedback", "", "", 200).body, "items", 0)
	id := submitOne(t, s, me)
	wantFields(t, s.call(t, me, "getMyFeedback", id, "", 200).body, object{"status": "received", "version": float64(1), "has_screenshot": false, "module": "today.next_stop"})
}

func TestFeedbackIsolationAndBookHistory(t *testing.T) {
	s, me, owner := feedbackSite(t, &config.Feedback{})
	book := textField(t, s.call(t, me, "createBook", "", exampleBook, 201).body, "id")
	other := s.login(t, "示例同行人乙")
	s.call(t, other, "acceptInvite", openInvite(t, s, me, book), "", 201)
	snapshot := func() string {
		var data string
		testdb.Require(t, s.pool.QueryRow(t.Context(), `SELECT jsonb_build_array(
   (SELECT jsonb_agg(to_jsonb(e) ORDER BY entity_key) FROM tp_entities e),
   (SELECT jsonb_agg(to_jsonb(g) ORDER BY id) FROM tp_change_sets g),
   (SELECT jsonb_agg(to_jsonb(s) ORDER BY id) FROM tp_snapshots s))::text`).Scan(&data))
		return data + string(exportResponse(t, s, me, book, "markdown", "GET", 200))
	}
	before := snapshot()
	activity := s.call(t, me, "listChanges", book, "", 200).body
	id := submitOne(t, s, me)
	for _, b := range []browser{other, owner} {
		rowsOf(t, s.call(t, b, "listMyFeedback", "", "", 200).body, "items", 0)
		s.call(t, b, "getMyFeedback", id, "", 404)
		s.call(t, b, "deleteMyFeedback", id, "", 404)
		s.call(t, b, "seenFeedback", "", fmt.Sprintf(`{"id":%q,"version":1}`, id), 404)
		for _, op := range []string{"resolveFeedback", "replyFeedback"} {
			s.call(t, b, op, id, `{}`, 404, "If-Match", `"1"`)
		}
	}
	for _, b := range []browser{other, me, {}} {
		s.call(t, b, "listOwnerFeedback", "", "", 404)
		for _, op := range []string{"getOwnerFeedback", "deleteOwnerFeedback", "feedbackScreenshot", "patchOwnerFeedback"} {
			s.call(t, b, op, id, "", 404)
		}
	}
	s.call(t, browser{}, "listMyFeedback", "", "", 401)
	ownerApp := s.nativeDev(t, "示例站长", "示例设备")
	s.native(t, ownerApp, "getOwnerFeedback", id, "", 404)
	s.native(t, ownerApp, "patchOwnerFeedback", id, `{}`, 404)
	s.call(t, browser{token: owner.token}, "deleteOwnerFeedback", id, "", 403)
	s.call(t, browser{token: me.token}, "deleteMyFeedback", id, "", 403)
	patchOwner(t, s, owner, id, 1, `{"status":"asking","phrase":"ask.frequency"}`, 200)
	s.call(t, me, "replyFeedback", id, `{"kind":"answer","text":"每次"}`, 200, "If-Match", `"2"`)
	s.call(t, owner, "deleteOwnerFeedback", id, "", 204)
	wantFields(t, s.call(t, me, "listChanges", book, "", 200).body, activity)
	if after := snapshot(); before != after {
		t.Fatal("book changed")
	}
	var replies int
	testdb.Require(t, s.pool.QueryRow(t.Context(), "SELECT count(*) FROM tp_feedback_replies").Scan(&replies))
	if replies != 0 {
		t.Fatal("orphan replies")
	}
}

func TestFeedbackAIForbidden(t *testing.T) {
	v := visitWithApp(t, nativeSettings())
	v.call(t, browser{}, "listMyFeedback", "", "", 403, v.bearer()...)
	v.call(t, browser{}, "listOwnerFeedback", "", "", 404, v.bearer()...)
	v.call(t, browser{}, "submitFeedback", "", "", 403, v.bearer()...)
}
