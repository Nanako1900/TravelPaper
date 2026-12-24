//go:build integration

package contract_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/config"
	"github.com/Nanako1900/TravelPaper/backend/internal/feedback"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

const (
	askBody      = `{"status":"asking","phrase":"ask.frequency"}`
	planBody     = `{"status":"planned"}`
	fixBody      = `{"status":"fixing"}`
	releaseBody  = `{"status":"released","fixed_in_commit":"123456789abc"}`
	declineBody  = `{"status":"declined","phrase":"decline.scope"}`
	considerBody = `{"status":"considering"}`
	answerBody   = `{"kind":"answer","text":"每次都这样"}`
	reopenBody   = `{"kind":"reopen","text":"再说一句"}`
	brokenBody   = `{"kind":"still_broken"}`
)

func feedbackRow(t *testing.T, s *site, id, status string, days int) {
	t.Helper()
	_, err := s.pool.Exec(t.Context(), `UPDATE tp_feedback SET status=$2,status_at=now()-$3*interval '24 hours',
 updated_at=now()-$3*interval '24 hours',version=1 WHERE id=$1`, id, status, days)
	testdb.Require(t, err)
}

func TestFeedbackHTTPMatrix(t *testing.T) {
	s, me, owner := feedbackSite(t, &config.Feedback{})
	id := submitOne(t, s, me)
	targets := map[string]string{"asking": askBody, "planned": planBody, "fixing": fixBody, "released": releaseBody, "declined": declineBody, "considering": considerBody, "received": `{"status":"received"}`, "closed": `{"status":"closed"}`}
	for from, allowed := range map[string][]string{
		"received":    {"asking", "considering", "planned", "declined"},
		"asking":      {"considering", "planned", "declined"},
		"considering": {"planned", "declined", "asking"},
		"planned":     {"fixing", "considering", "declined"},
		"fixing":      {"released", "considering", "declined"},
		"released":    {"fixing"}, "declined": nil, "closed": nil,
	} {
		for to, body := range targets {
			t.Run(from+"_"+to, func(t *testing.T) {
				feedbackRow(t, s, id, from, 0)
				want := 422
				if slices.Contains(allowed, to) {
					want = 200
				}
				result := patchOwner(t, s, owner, id, 1, body, want)
				if want == 200 && (result["status"] != to || result["version"] != float64(2)) {
					t.Fatal("bad transition")
				}
			})
		}
	}
	feedbackRow(t, s, id, "received", 0)
	for _, body := range []string{`{"status":"asking"}`, `{"status":"declined"}`, `{"decision":"fix"}`} {
		patchOwner(t, s, owner, id, 1, body, 422)
	}
	patchOwner(t, s, owner, id, 1, `{"status":"asking","phrase":"decline.scope"}`, 400)
	patchOwner(t, s, owner, id, 1, askBody, 200)
	patchOwner(t, s, owner, id, 1, planBody, 409)
	s.call(t, me, "replyFeedback", id, answerBody, 409, "If-Match", `"1"`)
	s.call(t, me, "resolveFeedback", id, `{}`, 422, "If-Match", `"2"`)
}

func TestFeedbackReopenLimitsAndSeen(t *testing.T) {
	s, me, owner := feedbackSite(t, &config.Feedback{})
	id := submitOne(t, s, me)
	for i := range 5 {
		patchOwner(t, s, owner, id, 2*i+1, askBody, 200)
		if i == 0 {
			for _, v := range []int{1, 2} {
				s.call(t, me, "seenFeedback", "", fmt.Sprintf(`{"id":%q,"version":%d}`, id, v), 204)
				if s.call(t, me, "getMyFeedback", id, "", 200).body["unread"] != (v == 1) {
					t.Fatal("lost unseen version")
				}
			}
		}
		s.call(t, me, "replyFeedback", id, answerBody, 200, "If-Match", fmt.Sprintf(`"%d"`, 2*i+2))
	}
	patchOwner(t, s, owner, id, 11, askBody, 422)
	for i, body := range []string{planBody, fixBody, releaseBody} {
		patchOwner(t, s, owner, id, 11+i, body, 200)
	}
	s.call(t, me, "replyFeedback", id, brokenBody, 200, "If-Match", `"14"`)
	patchOwner(t, s, owner, id, 15, declineBody, 200)
	s.call(t, me, "replyFeedback", id, reopenBody, 200, "If-Match", `"16"`)
	patchOwner(t, s, owner, id, 17, declineBody, 200)
	s.call(t, me, "replyFeedback", id, reopenBody, 422, "If-Match", `"18"`)
	id = submitOne(t, s, me)
	feedbackRow(t, s, id, "released", 0)
	s.call(t, me, "resolveFeedback", id, `{}`, 200, "If-Match", `"1"`)
	s.call(t, me, "replyFeedback", id, reopenBody, 200, "If-Match", `"2"`)
	s.call(t, me, "replyFeedback", id, answerBody, 422, "If-Match", `"3"`)
	feedbackRow(t, s, submitOne(t, s, me), "closed", 31)
	last := rowsOf(t, s.call(t, me, "listMyFeedback", "?limit=1", "", 200).body, "items", 1)[0]
	s.call(t, me, "replyFeedback", textField(t, last, "id"), reopenBody, 422, "If-Match", `"1"`)
}

func TestFeedbackExpiry(t *testing.T) {
	s, me, owner := feedbackSite(t, &config.Feedback{})
	service := feedback.New(s.pool)
	for status, days := range map[string]int{"asking": 14, "declined": 30, "released": 30} {
		id := submitOne(t, s, me)
		feedbackRow(t, s, id, status, days)
		testdb.Require(t, service.Cleanup(t.Context()))
		detail := s.call(t, me, "getMyFeedback", id, "", 200).body
		events := rowsOf(t, detail, "events", 2)
		wantFields(t, events[1], object{"actor": "system", "from": status, "to": "closed"})
		feedbackRow(t, s, id, "closed", 90)
		s.call(t, me, "getMyFeedback", id, "", 404)
	}
	id := textField(t, sendFeedback(t, s, submitRequest(t, s, me, feedbackKey(time.Now()), feedbackBody, b4CameraJPEG(t)), 201).body, "id")
	feedbackRow(t, s, id, "received", 180)
	s.call(t, owner, "feedbackScreenshot", id, "", 404)
	rowsOf(t, s.call(t, owner, "listOwnerFeedback", "", "", 200).body, "items", 0)
	testdb.Require(t, service.Cleanup(t.Context()))
	var n int
	testdb.Require(t, s.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM tp_feedback)+(SELECT count(*) FROM tp_feedback_events)+(SELECT count(*) FROM tp_feedback_images)`).Scan(&n))
	if n != 0 {
		t.Fatal("expired data remains")
	}
}

func TestFeedbackDailyQuotaAndPaging(t *testing.T) {
	s, me, owner := feedbackSite(t, &config.Feedback{})
	first := submitOne(t, s, me)
	last := submitOne(t, s, me)
	page := s.call(t, owner, "listOwnerFeedback", "?limit=1", "", 200).body
	if rowsOf(t, page, "items", 1)[0]["id"] != last {
		t.Fatal("list order")
	}
	page = s.call(t, owner, "listOwnerFeedback", "?cursor="+textField(t, page, "next_cursor"), "", 200).body
	if rowsOf(t, page, "items", 1)[0]["id"] != first || page["next_cursor"] != nil {
		t.Fatal("bad second page")
	}
	_, err := s.pool.Exec(t.Context(), `INSERT INTO tp_feedback_rate SELECT user_id,now()-interval '3 hours' FROM tp_feedback CROSS JOIN generate_series(1,9)`)
	testdb.Require(t, err)
	sendFeedback(t, s, submitRequest(t, s, me, feedbackKey(time.Now()), feedbackBody), 429)
}
