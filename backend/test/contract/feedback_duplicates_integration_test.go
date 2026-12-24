//go:build integration

package contract_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func appFeedback(t *testing.T, s *site) string {
	t.Helper()
	token := s.nativeDev(t, "示例同行人乙", "示例设备")
	body := strings.NewReplacer(`"web"`, `"ios"`, `"0123456789ab"`, `"1.0.0"`, `"build":null`, `"build":14`).Replace(feedbackBody)
	r := submitRequest(t, s, browser{}, feedbackKey(time.Now()), body)
	r.Header.Set("Authorization", "Bearer "+token)
	id := textField(t, sendFeedback(t, s, r, 201).body, "id")
	s.native(t, token, "getMyFeedback", id, "", 200)
	return id
}

func linkTo(id string) string { return fmt.Sprintf(`{"duplicate_of":%q}`, id) }

func TestFeedbackDuplicates(t *testing.T) {
	s, me, owner, read, write := queueFixture(t)
	other := s.login(t, "示例同行人乙")
	parent := submitOne(t, s, me)
	second := submitOne(t, s, other)
	app := appFeedback(t, s)
	processor(t, s, write, parent, 1, linkTo(second), 422)
	processor(t, s, write, parent, 1, linkTo(parent), 422)
	processor(t, s, write, second, 1, linkTo(parent), 200)
	processor(t, s, write, app, 1, linkTo(second), 422)
	processor(t, s, write, app, 1, linkTo(parent), 200)
	states := rowsOf(t, s.native(t, write, "listFeedbackStates", "", "", 200).body, "items", 3)
	for _, state := range states {
		if state["id"] != parent {
			wantFields(t, state, object{"duplicate_of": parent, "has_draft": false, "status": "received"})
		}
	}
	if queueItems(t, s, read, 1)[0]["id"] != parent {
		t.Fatal("duplicate queued")
	}
	processor(t, s, write, parent, 1, askBody, 200)
	state := s.call(t, other, "getMyFeedback", second, "", 200).body
	if state["status"] != "received" || state["linked"] != true || strings.Contains(fmt.Sprint(state), parent) || strings.Contains(fmt.Sprint(state), "ask.frequency") {
		t.Fatal("shared private progress")
	}
	s.call(t, me, "replyFeedback", parent, answerBody, 200, "If-Match", `"2"`)
	for i, body := range []string{planBody, fixBody, releaseBody} {
		processor(t, s, write, parent, i+3, body, 200)
		d := s.call(t, other, "getMyFeedback", second, "", 200).body
		if d["status"] != []string{"planned", "fixing", "released"}[i] {
			t.Fatal("same platform did not follow")
		}
		if i == 2 && d["fixed_in_commit"] != "123456789abc" {
			t.Fatal("missing release")
		}
	}
	state = s.call(t, owner, "getOwnerFeedback", app, "", 200).body
	wantFields(t, state, object{"status": "fixing", "fixed_in_build": nil, "duplicate_of": parent})
	processor(t, s, write, app, 4, releaseBody, 422)
	processor(t, s, write, app, 4, `{"status":"released","fixed_in_build":15}`, 200)
	s.call(t, me, "resolveFeedback", parent, `{}`, 200, "If-Match", `"6"`)
	for _, id := range []string{app, second} {
		d := s.call(t, other, "getMyFeedback", id, "", 200).body
		if d["status"] != "released" || d["linked"] != false {
			t.Fatal("resolution propagated")
		}
	}
	s.call(t, other, "replyFeedback", app, brokenBody, 200, "If-Match", `"6"`)
	if queueItems(t, s, read, 1)[0]["id"] != app {
		t.Fatal("missing still broken")
	}
}

func TestFeedbackUnlink(t *testing.T) {
	for _, action := range []string{"delete", "decline", "consider", "still_broken", "rollback"} {
		t.Run(action, func(t *testing.T) {
			s, me, _, read, write := queueFixture(t)
			parent, child := submitOne(t, s, me), submitOne(t, s, me)
			processor(t, s, write, parent, 1, planBody, 200)
			processor(t, s, write, child, 1, linkTo(parent), 200)
			events := rowsOf(t, s.call(t, me, "getMyFeedback", child, "", 200).body, "events", 3)
			wantFields(t, events[2], object{"actor": "system", "kind": "follow", "from": "received", "to": "planned"})
			want, linked := "received", false
			switch action {
			case "delete":
				s.call(t, me, "deleteMyFeedback", parent, "", 204)
				want = "planned"
			case "decline":
				processor(t, s, write, parent, 2, declineBody, 200)
			case "consider":
				processor(t, s, write, parent, 2, fixBody, 200)
				processor(t, s, write, parent, 3, considerBody, 200)
			default:
				processor(t, s, write, parent, 2, fixBody, 200)
				processor(t, s, write, parent, 3, releaseBody, 200)
				if action == "rollback" {
					processor(t, s, write, parent, 4, fixBody, 200)
					want, linked = "fixing", true
				} else {
					s.call(t, me, "replyFeedback", child, brokenBody, 200, "If-Match", `"4"`)
				}
			}
			d := s.call(t, me, "getMyFeedback", child, "", 200).body
			wantFields(t, d, object{"status": want, "linked": linked})
			if want == "received" && queueItems(t, s, read, 1)[0]["id"] != child {
				t.Fatal("not requeued")
			}
		})
	}
}
