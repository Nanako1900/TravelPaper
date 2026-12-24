//go:build integration

package contract_test

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/config"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/feedback"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func queueFixture(t *testing.T) (*site, browser, browser, string, string) {
	t.Helper()
	read, write := "tpfb."+core.RandomToken(), "tpfb."+core.RandomToken()
	s, b, o := feedbackSite(t, &config.Feedback{ReadDigest: core.LinkDigest(read), WriteDigest: core.LinkDigest(write)})
	return s, b, o, read, write
}

func processor(t *testing.T, s *site, token, id string, v int, body string, want int) object {
	t.Helper()
	out := s.native(t, token, "patchFeedbackQueue", id, body, want, "If-Match", fmt.Sprintf(`"%d"`, v)).body
	for _, secret := range []string{"示例", "has_screenshot", "display_name", "text", "request_id", "replies", "payload", "user_id", "草稿"} {
		if strings.Contains(fmt.Sprint(out), secret) {
			t.Fatal("private fields in processor response")
		}
	}
	return out
}

func queueItems(t *testing.T, s *site, token string, n int) []object {
	t.Helper()
	return rowsOf(t, s.native(t, token, "readFeedbackQueue", "", "", 200).body, "items", n)
}

func TestFeedbackTokenSeparation(t *testing.T) {
	s, b, _, read, write := queueFixture(t)
	id := submitOne(t, s, b)
	for name, token := range map[string]string{"read": read, "write": write} {
		t.Run(name, func(t *testing.T) {
			// Probe all methods declared in the contract plus public and MCP surfaces.
			for path, item := range obj(t, s.d.root["paths"]) {
				for method, raw := range obj(t, item) {
					if method == "parameters" {
						continue
					}
					op := obj(t, raw)["operationId"]
					if token == read && op == "readFeedbackQueue" || token == write && (op == "patchFeedbackQueue" || op == "listFeedbackStates") {
						continue
					}
					r := httptest.NewRequestWithContext(t.Context(), strings.ToUpper(method), strings.NewReplacer("{", "", "}", "").Replace(path), nil)
					r.Header.Set("Authorization", "Bearer "+token)
					w := httptest.NewRecorder()
					s.handler.ServeHTTP(w, r)
					if w.Code != 401 || w.Header().Get("Set-Cookie") != "" || strings.Contains(w.Body.String(), token) {
						t.Fatalf("%s %s returned %d", method, path, w.Code)
					}
				}
			}
			for _, route := range []string{"POST /mcp", "GET /s/example", "GET /", "GET /oauth/authorize", "HEAD /api/v1/feedback-queue", "HEAD /api/v1/feedback-queue/status", "DELETE /api/v1/feedback-queue/" + id, "POST /api/v1/me/feedback/" + id + "/resolve"} {
				method, path, _ := strings.Cut(route, " ")
				r := httptest.NewRequestWithContext(t.Context(), method, path, nil)
				r.Header.Set("Authorization", "Bearer "+token)
				r.ContentLength = 1 << 30
				w := httptest.NewRecorder()
				s.handler.ServeHTTP(w, r)
				if w.Code != 401 {
					t.Errorf("%s got %d", route, w.Code)
				}
			}
			op := "readFeedbackQueue"
			if token == write {
				op = "listFeedbackStates"
			}
			s.call(t, b, op, "", "", 401, "Authorization", "Bearer "+token)
			s.native(t, token, op, "", "", 401, "Authorization", "Bearer "+token)
			s.native(t, "tpfb."+core.RandomToken(), op, "", "", 401)
			s.call(t, b, op, "", "", 401)
			s.call(t, browser{}, op, "", "", 401)
		})
	}
	processor(t, s, read, id, 1, planBody, 401)
	processor(t, s, write, id, 1, `{"status":"closed"}`, 422)
	rowsOf(t, s.call(t, b, "getMyFeedback", id, "", 200).body, "events", 1)
	if strings.Contains(s.logs.String(), read) || strings.Contains(s.logs.String(), write) {
		t.Fatal("token logged")
	}
}

func TestFeedbackOptionalConfiguration(t *testing.T) {
	for _, mode := range []string{"none", "read", "write"} {
		t.Run(mode, func(t *testing.T) {
			token := "tpfb." + core.RandomToken()
			cfg := config.Config{AuthMode: "dev", SessionSecret: core.RandomToken(), PublicURL: "http://127.0.0.1:8080"}
			if mode == "read" {
				cfg.Feedback = &config.Feedback{ReadDigest: core.LinkDigest(token)}
			}
			if mode == "write" {
				cfg.Feedback = &config.Feedback{WriteDigest: core.LinkDigest(token)}
			}
			s := newSite(t, cfg)
			b := s.login(t, "示例同行人")
			id := submitOne(t, s, b)
			s.call(t, b, "getMyFeedback", id, "", 200)
			s.call(t, b, "listOwnerFeedback", "", "", 404)
			if mode == "read" {
				queueItems(t, s, token, 1)
			} else {
				s.call(t, browser{}, "readFeedbackQueue", "", "", 404)
			}
			if mode == "write" {
				s.native(t, token, "listFeedbackStates", "", "", 200)
			} else {
				s.call(t, browser{}, "listFeedbackStates", "", "", 404)
				s.call(t, browser{}, "patchFeedbackQueue", id, planBody, 404)
			}
		})
	}
}

func TestFeedbackDraftAndDecision(t *testing.T) {
	s, me, owner, read, write := queueFixture(t)
	id := textField(t, sendFeedback(t, s, submitRequest(t, s, me, feedbackKey(time.Now()), feedbackBody, b4CameraJPEG(t)), 201).body, "id")
	item := queueItems(t, s, read, 1)[0]
	if item["has_screenshot"] != true || item["text"] == nil || strings.Contains(fmt.Sprint(item), "request_id") {
		t.Fatal("wrong reader projection")
	}
	for _, bad := range []string{`{"status":"asking","text":"自由文字"}`, `{"decision":"fix"}`, `{"send_draft":true}`, `{"status":"asking","phrase":"unknown"}`, fmt.Sprintf(`{"draft":%q}`, strings.Repeat("文", 301))} {
		processor(t, s, write, id, 1, bad, 400)
	}
	d := processor(t, s, write, id, 1, `{"draft":"待审草稿","task_id":"EX-1"}`, 200)
	wantFields(t, d, object{"has_draft": true, "version": float64(2), "task_id": "EX-1"})
	processor(t, s, write, id, 1, planBody, 409)
	status := rowsOf(t, s.native(t, write, "listFeedbackStates", "", "", 200).body, "items", 1)[0]
	if fmt.Sprint(status) != fmt.Sprint(d) {
		t.Fatal("status differs from patch")
	}
	queueItems(t, s, read, 0)
	mine := s.call(t, me, "getMyFeedback", id, "", 200).body
	rowsOf(t, mine, "events", 1)
	list := s.call(t, me, "listMyFeedback", "", "", 200).body
	conflict := s.call(t, me, "replyFeedback", id, answerBody, 409, "If-Match", `"1"`).body
	for _, v := range []object{mine, list, conflict} {
		if strings.Contains(fmt.Sprint(v), "草稿") || strings.Contains(fmt.Sprint(v), "EX-1") {
			t.Fatal("draft or task disclosed")
		}
	}
	if mine["unread"] != false || s.call(t, owner, "getOwnerFeedback", id, "", 200).body["draft"] != "待审草稿" {
		t.Fatal("draft visibility")
	}
	patchOwner(t, s, owner, id, 2, `{"draft":"修改后的问题"}`, 200)
	patchOwner(t, s, owner, id, 3, `{"send_draft":true,"status":"asking"}`, 200)
	mine = s.call(t, me, "getMyFeedback", id, "", 200).body
	if rowsOf(t, mine, "events", 2)[1]["text"] != "修改后的问题" || mine["unread"] != true {
		t.Fatal("approved draft missing")
	}
	s.call(t, me, "replyFeedback", id, answerBody, 200, "If-Match", `"4"`)
	if !strings.Contains(fmt.Sprint(queueItems(t, s, read, 1)), "每次都这样") {
		t.Fatal("missing answer")
	}
	processor(t, s, write, id, 5, considerBody, 200)
	processor(t, s, write, id, 6, planBody, 422)
	patchOwner(t, s, owner, id, 6, `{"decision":"fix"}`, 200)
	processor(t, s, write, id, 7, declineBody, 422)
	processor(t, s, write, id, 7, planBody, 200)
	if processor(t, s, write, id, 8, considerBody, 200)["decision"] != nil {
		t.Fatal("stale decision")
	}
	processor(t, s, write, id, 9, planBody, 422)
	patchOwner(t, s, owner, id, 9, `{"decision":"ask"}`, 200)
	processor(t, s, write, id, 10, askBody, 200)
	processor(t, s, write, id, 11, considerBody, 200)
	patchOwner(t, s, owner, id, 12, `{"decision":"decline"}`, 200)
	processor(t, s, write, id, 13, declineBody, 200)
}

func TestFeedbackPriorityAndWithdrawal(t *testing.T) {
	s, me, _, read, write := queueFixture(t)
	feature := strings.Replace(feedbackBody, "bug", "feature", 1)
	first := textField(t, sendFeedback(t, s, submitRequest(t, s, me, feedbackKey(time.Now()), feature), 201).body, "id")
	bug := submitOne(t, s, me)
	id := textField(t, sendFeedback(t, s, submitRequest(t, s, me, feedbackKey(time.Now()), feature), 201).body, "id")
	for i, body := range []string{planBody, fixBody, releaseBody} {
		processor(t, s, write, id, i+1, body, 200)
	}
	processor(t, s, write, id, 4, `{"status":"closed"}`, 422)
	s.call(t, me, "replyFeedback", id, brokenBody, 200, "If-Match", `"4"`)
	for i, x := range queueItems(t, s, read, 3) {
		if x["id"] != []string{id, bug, first}[i] {
			t.Fatal("priority")
		}
	}
	s.call(t, me, "deleteMyFeedback", id, "", 204)
	queueItems(t, s, read, 2)
	processor(t, s, write, id, 5, planBody, 404)
	page := s.native(t, write, "listFeedbackStates", "?limit=2", "", 200).body
	rowsOf(t, page, "items", 2)
	page = s.native(t, write, "listFeedbackStates", "?cursor="+textField(t, page, "next_cursor"), "", 200).body
	if fmt.Sprint(page["withdrawn_ids"]) != "["+id+"]" || page["next_cursor"] != nil {
		t.Fatal("missing withdrawal")
	}
	_, err := s.pool.Exec(t.Context(), `UPDATE tp_feedback_withdrawn SET withdrawn_at=now()-interval '30 days'`)
	testdb.Require(t, err)
	testdb.Require(t, feedback.New(s.pool).Cleanup(t.Context()))
	if strings.Contains(fmt.Sprint(s.native(t, write, "listFeedbackStates", "", "", 200).body), id) {
		t.Fatal("withdrawal retained")
	}
}

func TestFeedbackQueueCapAndConcurrentChange(t *testing.T) {
	s, me, owner, read, write := queueFixture(t)
	id := submitOne(t, s, me)
	_, err := s.pool.Exec(t.Context(), `INSERT INTO tp_feedback(id,user_id,created_at,updated_at,status_at,status,payload)
 SELECT ('0195f000-0000-7000-8000-'||lpad(i::text,12,'0'))::uuid,user_id,now(),now(),now(),'received',payload FROM tp_feedback CROSS JOIN generate_series(1,21) i`)
	testdb.Require(t, err)
	if queueItems(t, s, read, 20)[0]["id"] != id {
		t.Fatal("oldest submission missing")
	}
	client := s.request(t, owner, "patchOwnerFeedback", id, askBody, "If-Match", `"1"`)
	worker := s.request(t, browser{}, "patchFeedbackQueue", id, planBody, "If-Match", `"1"`, "Authorization", "Bearer "+write)
	a, b := httptest.NewRecorder(), httptest.NewRecorder()
	var wg sync.WaitGroup
	wg.Go(func() { s.handler.ServeHTTP(a, client) })
	wg.Go(func() { s.handler.ServeHTTP(b, worker) })
	wg.Wait()
	if a.Code != 200 && b.Code != 200 || a.Code != 409 && b.Code != 409 {
		t.Fatalf("concurrent responses %d %d", a.Code, b.Code)
	}
	s.check(t, "patchOwnerFeedback", a, a.Code)
	s.check(t, "patchFeedbackQueue", b, b.Code)
	rowsOf(t, s.call(t, me, "getMyFeedback", id, "", 200).body, "events", 2)
}
