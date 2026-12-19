package contract_test

import (
	"slices"
	"strings"
	"testing"
)

// Map each mutation of an existing entity to its concurrency boundary.
// Removing both the parameter and the conflict response must still fail.
var versioned = map[string]string{
	"patchBook": "Book", "archiveBook": "Book", "unarchiveBook": "Book", "setInvite": "Book",
	"requestBookDeletion": "Book", "approveBookDeletion": "Book", "cancelBookDeletion": "Book",
	"patchMember": "Member", "unclaimMember": "Member", "leaveBook": "Member",
	"requestMemberRemoval": "Member", "approveMemberRemoval": "Member", "cancelMemberRemoval": "Member",
	"patchDay":  "DaySummary",
	"patchItem": "Item", "moveItem": "Item", "deleteItem": "Item",
	"upsertLeg": "Leg", "patchLeg": "Leg", "deleteLeg": "Leg",
	"patchBooking": "Booking", "deleteBooking": "Booking", "claimBooking": "Booking",
	"unclaimBooking": "Booking", "markBookingBooked": "Booking",
}

func TestMilestoneOneOperations(t *testing.T) {
	d := load(t)
	found := map[string]bool{}
	for path, entry := range obj(t, d.root["paths"]) {
		for method, v := range obj(t, entry) {
			if method == "parameters" {
				continue
			}
			op := obj(t, v)
			id, ok := op["operationId"].(string)
			if !ok || id == "" {
				t.Fatalf("%s %s needs operationId", method, path)
			}
			if op["x-milestone"] != nil || id == "healthz" || id == "readyz" {
				continue // Independently checked by the inventory and probe tests.
			}
			found[id] = true
			t.Run(id, func(t *testing.T) {
				refs := d.checkResponses(t, op, method != "get" && !strings.HasPrefix(path, "/auth/"))
				d.checkParameters(t, op, method, id, refs)
			})
		}
	}
	for id := range versioned {
		if !found[id] {
			t.Errorf("missing versioned operation %s", id)
		}
	}
}

func TestChangeListDocumentsDefaultAndHeldFilter(t *testing.T) {
	d := load(t)
	op := operation(t, d, "/changes", "get")
	description, _ := op["description"].(string)
	if !strings.Contains(description, "全部可见状态") {
		t.Error("the operation must describe the default as all visible states")
	}
	params, _ := op["parameters"].([]any)
	var status object
	for _, raw := range params {
		p, _ := d.resolve(t, obj(t, raw), "")
		if p["in"] == "query" && p["name"] == "status" {
			status = p
		}
	}
	if status["required"] != false || status["example"] != "held" || obj(t, status["schema"])["default"] != nil {
		t.Fatal("status must be optional with held as an example, not a default")
	}
	response := obj(t, op["responses"])["200"]
	for _, name := range []string{"recent", "held"} {
		items, ok := namedExample(t, response, name)["items"].([]any)
		if !ok || len(items) == 0 {
			t.Fatalf("empty change list example %s", name)
		}
		seen := map[string]bool{}
		for _, raw := range items {
			state, _ := obj(t, raw)["status"].(string)
			if name == "held" && state != "held" {
				t.Errorf("filtered change list included %q", state)
			}
			seen[state] = true
		}
		if name == "recent" && (!seen["applied"] || !seen["held"]) {
			t.Errorf("expected both applied and held changes in the default list, got %v", seen)
		}
	}
}

func TestHeldDecisionsRejectOpenGroups(t *testing.T) {
	d := load(t)
	for _, action := range []string{"confirm", "discard"} {
		t.Run(action, func(t *testing.T) {
			path := "/api/v1/books/{book_id}/changes/{change_set_id}/" + action
			op := obj(t, obj(t, obj(t, d.root["paths"])[path])["post"])
			r := obj(t, obj(t, op["responses"])["422"])
			media := obj(t, obj(t, r["content"])["application/json"])
			rules := map[string]bool{}
			for _, example := range samples(t, media) {
				p := obj(t, obj(t, example)["error"])
				if p["code"] != "rule_violation" {
					t.Fatalf("422 code = %v, want rule_violation", p["code"])
				}
				rule, ok := obj(t, p["details"])["rule"].(string)
				if !ok {
					t.Fatal("missing 422 rule name")
				}
				rules[rule] = true
			}
			for _, rule := range []string{"change_set_open", "not_held"} {
				if !rules[rule] {
					t.Errorf("missing 422 rule %s", rule)
				}
			}
			if rules["held_target_changed"] != (action == "confirm") {
				t.Error("only confirmation checks the held target versions")
			}
		})
	}
}

func (d document) checkParameters(t *testing.T, op object, method, id string, refs map[string]string) {
	t.Helper()
	headers := map[string]object{}
	if params, ok := op["parameters"].([]any); ok {
		for _, p := range params {
			param, _ := d.resolve(t, obj(t, p), "")
			if param["in"] == "header" {
				name, _ := param["name"].(string)
				headers[name] = param
			}
		}
	}
	if (headers["X-TP-CSRF"] != nil) != (method != "get" && id != "devLogin") {
		t.Error("unexpected CSRF parameter policy")
	}
	if (headers["Idempotency-Key"] != nil) != (method == "post") {
		t.Error("unexpected POST idempotency policy")
	}
	match := headers["If-Match"]
	want := versioned[id]
	if (match != nil) != (want != "") || refs["version_conflict"] != want {
		t.Errorf("If-Match present=%v, details.current=%q, expected entity %q", match != nil, refs["version_conflict"], want)
	}
	if match != nil {
		if match["required"] != (id != "upsertLeg") {
			t.Error("only PUT legs may omit If-Match on creation")
		}
		quoted := obj(t, match["schema"])
		if quoted["$ref"] != schemas+"QuotedVersion" {
			t.Errorf("unrecognized version parameter: %v", quoted)
		}
	}
	if method != "get" {
		checkWritePolicy(t, op, id, headers)
		if _, ok := refs["book_archived"]; !ok {
			t.Error("missing book_archived")
		}
	}
	if method == "patch" || method == "put" || (method == "post" && id != "logout") {
		content := obj(t, obj(t, op["requestBody"])["content"])
		checkExample(t, obj(t, content["application/json"]))
		if method == "patch" {
			checkExample(t, obj(t, content["application/merge-patch+json"]))
		}
	}
}

func checkWritePolicy(t *testing.T, op object, id string, headers map[string]object) {
	t.Helper()
	security, ok := op["security"].([]any)
	if !ok {
		t.Fatal("expected an explicit security policy")
	}
	if id == "devLogin" {
		if len(security) != 0 {
			t.Error("dev login has no previous session")
		}
		return
	}
	var web, bearer bool
	for _, raw := range security {
		s := obj(t, raw)
		switch {
		case len(s) == 2 && s["Session"] != nil && s["Csrf"] != nil:
			web = true
		case len(s) == 1 && s["Bearer"] != nil:
			bearer = true
		default:
			t.Errorf("unexpected authentication alternative: %v", s)
		}
	}
	if !web || headers["X-TP-CSRF"]["required"] != !bearer {
		t.Error("web writes require session and CSRF together, Bearer writes omit CSRF")
	}
	switch id {
	case "logout", "requestBookDeletion", "cancelBookDeletion", "approveBookDeletion",
		"requestMemberRemoval", "approveMemberRemoval", "cancelMemberRemoval", "setInvite", "acceptInvite",
		"confirmChangeSet", "discardChangeSet":
		if bearer {
			t.Error("a web-only action allows Bearer")
		}
	}
	responses := obj(t, op["responses"])
	if (responses["202"] != nil) != bearer {
		t.Error("only writes available to AI connections may return HeldResult")
	}
	if bearer {
		resp := obj(t, responses["202"])
		if resp["$ref"] != "#/components/responses/Held" {
			t.Errorf("expected shared held response, got %v", resp)
		}
	}
}

func checkExample(t *testing.T, media object) {
	t.Helper()
	if media["schema"] == nil || len(samples(t, media)) == 0 {
		t.Fatal("every JSON media type needs a schema and an example")
	}
}

func (d document) checkResponses(t *testing.T, op object, businessWrite bool) map[string]string {
	t.Helper()
	responses := obj(t, op["responses"])
	for _, status := range []string{"400", "413", "429", "500"} {
		if responses[status] == nil {
			t.Errorf("missing %s response", status)
		}
	}
	found := map[string]string{}
	for status, link := range responses {
		resp, _ := d.resolve(t, obj(t, link), "")
		headers := obj(t, resp["headers"])
		if headers["X-Request-ID"] == nil {
			t.Errorf("%s missing request ID", status)
		}
		if businessWrite && strings.HasPrefix(status, "2") && headers["X-Change-Set"] == nil {
			t.Errorf("%s missing change set", status)
		}
		if status == "302" || status == "204" {
			if resp["content"] != nil {
				t.Errorf("%s should have no body", status)
			}
			name := "X-Change-Set"
			if status == "302" {
				name = "Location"
			} else if !businessWrite {
				name = "Set-Cookie"
			}
			header, _ := d.resolve(t, obj(t, headers[name]), "")
			checkExample(t, header)
			continue
		}
		media := obj(t, obj(t, resp["content"])["application/json"])
		checkExample(t, media)
		if strings.HasPrefix(status, "4") || strings.HasPrefix(status, "5") {
			d.checkErrors(t, status, media, found)
		}
	}
	return found
}

var codes = map[string][]string{
	"400": {"invalid_request"}, "401": {"unauthenticated"}, "403": {"forbidden", "human_only"},
	"404": {"not_found"}, "405": {"method_not_allowed"}, "409": {"book_archived", "version_conflict", "needs_second_approval"},
	"413": {"payload_too_large"}, "422": {"rule_violation"}, "429": {"rate_limited"}, "500": {"internal"},
	"503": {"unavailable"},
}

func (d document) checkErrors(t *testing.T, status string, media object, found map[string]string) {
	t.Helper()
	envelope, _ := d.resolve(t, obj(t, media["schema"]), "")
	problem := obj(t, obj(t, envelope["properties"])["error"])
	branches, ok := problem["oneOf"].([]any)
	if !ok {
		branches = []any{problem}
	}
	for _, v := range branches {
		branch, _ := d.resolve(t, obj(t, v), "")
		props := obj(t, branch["properties"])
		code, _ := obj(t, props["code"])["const"].(string)
		if !slices.Contains(codes[status], code) {
			t.Errorf("HTTP %s cannot return %q", status, code)
		}
		found[code] = ""
		if code == "version_conflict" {
			details := obj(t, props["details"])
			current := obj(t, obj(t, details["properties"])["current"])
			ref, _ := current["$ref"].(string)
			if ref == "" {
				t.Fatal("version conflict must name a current entity")
			}
			found[code] = strings.TrimPrefix(ref, schemas)
		}
	}
}
