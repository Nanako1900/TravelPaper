package contract_test

import (
	"slices"
	"strings"
	"testing"
)

// Map each mutation of an existing entity to its concurrency boundary.
// Removing both the parameter and the conflict response must still fail.
var versioned = map[string]string{
	"replyFeedback": "MyFeedbackDetail", "resolveFeedback": "MyFeedbackDetail",
	"patchOwnerFeedback": "OwnerFeedbackDetail", "patchFeedbackQueue": "FeedbackState",
	"patchAlbumPhoto": "AlbumPhoto", "deleteAlbumPhoto": "AlbumPhoto",
	"restoreAlbumPhoto": "AlbumPhoto", "useAlbumPhoto": "AlbumCoverTarget",
	"patchBook": "Book", "archiveBook": "Book", "unarchiveBook": "Book",
	"requestBookDeletion": "Book", "approveBookDeletion": "Book", "cancelBookDeletion": "Book",
	"patchMember": "Member", "unclaimMember": "Member", "leaveBook": "Member",
	"requestMemberRemoval": "Member", "approveMemberRemoval": "Member", "cancelMemberRemoval": "Member",
	"patchDay":     "DaySummary",
	"addCandidate": "Item", "patchCandidate": "Item", "removeCandidate": "Item",
	"orderCandidates": "Item", "chooseCandidate": "Item", "cancelChoice": "Item",
	"patchItem": "Item", "moveItem": "Item", "deleteItem": "Item",
	"upsertLeg": "Leg", "patchLeg": "Leg", "deleteLeg": "Leg",
	"patchBooking": "Booking", "deleteBooking": "Booking", "claimBooking": "Booking",
	"unclaimBooking": "Booking", "markBookingBooked": "Booking",
	"patchExpense": "Expense", "deleteExpense": "Expense", "setRate": "Rate",
	"confirmTransfer": "StoredTransfer", "cancelTransfer": "StoredTransfer",
	"patchAIConnection": "AIConnection", "deleteAIConnection": "AIConnection",
	"restoreDifference": "RestoreCurrent",
	"fileAttachment":    "Attachment", "deleteAttachment": "Attachment",
	"patchPage": "Page", "movePage": "Page", "deletePage": "Page",
	"writeJournal": "Journal", "setShare": "ShareSettings",
}

func TestReleasedBusinessOperations(t *testing.T) {
	d := load(t)
	found := map[string]bool{}
	for path, entry := range obj(t, d.root["paths"]) {
		item := obj(t, entry)
		for method, v := range item {
			if method == "parameters" {
				continue
			}
			op := obj(t, v)
			id, ok := op["operationId"].(string)
			if !ok || id == "" {
				t.Fatalf("%s %s needs operationId", method, path)
			}
			if id == "healthz" || id == "readyz" {
				continue // Independently checked by the inventory and probe tests.
			}
			found[id] = true
			t.Run(id, func(t *testing.T) {
				refs := d.checkResponses(t, op, method, path)
				d.checkParameters(t, item, op, method, id, refs)
			})
		}
	}
	for id := range versioned {
		if !found[id] {
			t.Errorf("missing versioned operation %s", id)
		}
	}
}

func TestGETOperationsOmitRequestBodyErrors(t *testing.T) {
	d := load(t)
	for path, entry := range obj(t, d.root["paths"]) {
		get, ok := obj(t, entry)["get"].(object)
		if !ok {
			continue
		}
		responses := obj(t, get["responses"])
		if get["requestBody"] != nil || responses["413"] != nil {
			t.Errorf("GET %s must not accept a body or return a payload-size error", path)
		}
		// B8 and B9 declare query validation on these endpoints.
		id, _ := get["operationId"].(string)
		query := get["x-milestone"] == 12.0 || slices.Contains([]string{"listAlbumPhotos", "listAlbumActivity", "downloadAlbum", "login", "listAppSessions"}, id)
		if (responses["400"] != nil) != query || query && obj(t, responses["400"])["$ref"] != "#/components/responses/InvalidRequest" {
			t.Errorf("GET %s unexpected query error policy", path)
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
		items, ok := d.example(t, response, name)["items"].([]any)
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

func TestHeldDecisionsReturnNewStatusAndRejectNonHeldGroups(t *testing.T) {
	d := load(t)
	for action, status := range map[string]string{"confirm": "applied", "discard": "discarded"} {
		t.Run(action, func(t *testing.T) {
			op := operation(t, d, "/changes/{change_set_id}/"+action, "post")
			responses := obj(t, op["responses"])
			if got := d.example(t, responses["200"], "default")["status"]; got != status {
				t.Errorf("status = %v, want %s", got, status)
			}
			r, _ := d.resolve(t, obj(t, responses["422"]), "")
			var notHeld bool
			for _, example := range d.samples(t, mediaType(t, r)) {
				p := obj(t, obj(t, example)["error"])
				if p["code"] != "rule_violation" {
					t.Fatalf("422 code = %v, want rule_violation", p["code"])
				}
				rule, ok := obj(t, p["details"])["rule"].(string)
				if !ok {
					t.Fatal("missing 422 rule name")
				}
				switch rule {
				case "not_held":
					notHeld = true
				case "change_set_open", "held_target_changed":
					t.Errorf("obsolete 422 rule %s", rule)
				}
			}
			if !notHeld {
				t.Error("missing 422 rule not_held")
			}
		})
	}
}

func (d document) checkParameters(t *testing.T, item, op object, method, id string, refs map[string]string) {
	t.Helper()
	headers := map[string]object{}
	for _, owner := range []object{item, op} {
		params, _ := owner["parameters"].([]any)
		for _, p := range params {
			param, _ := d.resolve(t, obj(t, p), "")
			if param["in"] == "header" {
				name, _ := param["name"].(string)
				headers[name] = param
			}
		}
	}
	if (headers["X-TP-CSRF"] != nil) != (method != "get" && id != "devLogin" && id != "exchangeAppSession" && id != "patchFeedbackQueue") {
		t.Error("unexpected CSRF parameter policy")
	}
	album := op["x-milestone"] == 8.0
	if (headers["Idempotency-Key"] != nil) != (method == "post" && id != "exchangeAppSession" && (!album || id == "useAlbumPhoto") && (op["x-milestone"] != 12.0 || id == "submitFeedback")) {
		t.Error("unexpected POST idempotency policy")
	}
	if key := headers["Idempotency-Key"]; key != nil && key["required"] != (id == "recordTransferReceived" || id == "submitFeedback") {
		t.Error("only recording a receipt or submitting feedback requires an idempotency key")
	}
	checkVersionPolicy(t, op, id, headers["If-Match"], refs["version_conflict"])
	if method != "get" {
		checkWritePolicy(t, op, id, headers)
		archivable := op["x-milestone"] != 12.0 && id != "createAlbumDownload" && id != "devLogin" && id != "logout" && id != "createBook" &&
			id != "patchAIConnection" && id != "deleteAIConnection" && id != "setShare" &&
			id != "exchangeAppSession" && id != "revokeAppSession"
		if _, ok := refs["book_archived"]; ok != archivable {
			t.Errorf("book_archived declared = %v, want %v", ok, archivable)
		}
		if id == "confirmChangeSet" || id == "discardChangeSet" {
			for _, code := range []string{"forbidden", "human_only"} {
				if _, ok := refs[code]; !ok {
					t.Errorf("missing 403 %s", code)
				}
			}
		}
	}
	if method == "patch" || method == "put" || (method == "post" && id != "logout") {
		content := obj(t, obj(t, op["requestBody"])["content"])
		typ := "application/json"
		switch id {
		case "uploadAlbumContent":
			typ = "application/octet-stream"
		case "uploadAlbumPreview":
			typ = "image/jpeg"
		case "uploadAttachment", "addPhoto", "submitFeedback":
			typ = "multipart/form-data"
		}
		d.checkExample(t, obj(t, content[typ]))
		if method == "patch" {
			d.checkExample(t, obj(t, content["application/merge-patch+json"]))
		}
	}
}

func checkVersionPolicy(t *testing.T, op object, id string, match object, current string) {
	t.Helper()
	want := versioned[id]
	if id == "moveAlbumPhotos" || id == "deleteAlbumPhotos" || id == "restoreAlbumPhotos" {
		if match != nil || current != "AlbumPhoto" {
			t.Error("batch versions belong in photos, with the conflicting AlbumPhoto in details.current")
		}
		return
	}
	if (match != nil) != (want != "") || current != want {
		t.Errorf("If-Match present=%v, details.current=%q, expected entity %q", match != nil, current, want)
	}
	if match == nil {
		return
	}
	if match["required"] != (id != "upsertLeg" && id != "setRate" && id != "cancelBookDeletion" && id != "restoreDifference" && id != "writeJournal") {
		t.Error("If-Match may be omitted only on creation or restoration by book or group")
	}
	quoted := obj(t, match["schema"])
	if quoted["$ref"] != schemas+"QuotedVersion" {
		t.Errorf("unrecognized version parameter: %v", quoted)
	}
	name := strings.TrimSuffix(want, "Summary")
	switch id {
	case "requestBookDeletion", "approveBookDeletion", "requestMemberRemoval", "approveMemberRemoval":
		name += "Approval"
	}
	conflict := obj(t, obj(t, op["responses"])["409"])
	if conflict["$ref"] != "#/components/responses/"+name+"Conflict" {
		t.Errorf("%s must use the shared %sConflict response", id, name)
	}
}

func checkWritePolicy(t *testing.T, op object, id string, headers map[string]object) {
	t.Helper()
	security, ok := op["security"].([]any)
	if !ok {
		t.Fatal("expected an explicit security policy")
	}
	if id == "devLogin" || id == "exchangeAppSession" {
		if len(security) != 0 {
			t.Error("issuing a session cannot require a previous session")
		}
		return
	}
	if id == "patchFeedbackQueue" {
		if len(security) != 1 || len(obj(t, security[0])) != 1 || obj(t, security[0])["FeedbackWrite"] == nil || headers["X-TP-CSRF"] != nil || obj(t, op["responses"])["202"] != nil {
			t.Error("queue writes require just FeedbackWrite")
		}
		return
	}
	var web, app, bearer bool
	for _, raw := range security {
		s := obj(t, raw)
		switch {
		case len(s) == 2 && s["Session"] != nil && s["Csrf"] != nil:
			web = true
		case len(s) == 1 && s["AppSession"] != nil:
			app = true
		case len(s) == 1 && s["Bearer"] != nil:
			bearer = true
		default:
			t.Errorf("unexpected authentication alternative: %v", s)
		}
	}
	owner := id == "patchOwnerFeedback" || id == "deleteOwnerFeedback"
	if op["x-milestone"] == 12.0 && bearer {
		t.Error("feedback never accepts AI credentials")
	}
	if !web || app == owner || headers["X-TP-CSRF"]["required"] != false {
		t.Error("web writes require session and CSRF together, Bearer writes omit CSRF")
	}
	switch id {
	case "logout", "revokeAppSession", "createMember", "unclaimMember", "leaveBook", "requestBookDeletion", "cancelBookDeletion", "approveBookDeletion",
		"requestMemberRemoval", "approveMemberRemoval", "cancelMemberRemoval", "setInvite", "acceptInvite",
		"confirmChangeSet", "discardChangeSet", "confirmTransfer", "cancelTransfer", "recordTransferReceived",
		"patchAIConnection", "deleteAIConnection", "setFinalSnapshot", "restoreSnapshot", "setShare":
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

func (d document) checkExample(t *testing.T, media object) {
	t.Helper()
	if media["schema"] == nil || len(d.samples(t, media)) == 0 {
		t.Fatal("every media type needs a schema and an example")
	}
}

func (d document) checkResponses(t *testing.T, op object, method, path string) map[string]string {
	t.Helper()
	account := op["x-milestone"] == 12.0 || strings.HasPrefix(path, "/api/v1/me/ai-connections") || strings.HasPrefix(path, "/api/v1/me/app-sessions")
	album := strings.HasPrefix(path, "/api/v1/books/{book_id}/album") && op["operationId"] != "useAlbumPhoto"
	businessWrite := method != "get" && !strings.HasPrefix(path, "/auth/") && !account && !album
	responses := obj(t, op["responses"])
	required := []string{"500"}
	if path != "/.well-known/apple-app-site-association" && (op["x-milestone"] != 12.0 || op["operationId"] == "submitFeedback") {
		required = append(required, "429")
	}
	if method != "get" {
		required = append(required, "400", "413")
	}
	for _, status := range required {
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
		if (account || album) && (headers["X-Change-Set"] != nil || headers["Set-Cookie"] != nil) {
			t.Error("out-of-history operation changed the book or replaced the session")
		}
		if status == "304" && (op["operationId"] == "getAlbumThumb" || op["operationId"] == "getAlbumPreview") {
			if resp["content"] != nil || headers["Cache-Control"] == nil || headers["ETag"] == nil {
				t.Error("conditional preview needs cache headers and an empty body")
			}
			continue
		}
		if status == "416" && op["operationId"] == "downloadAlbumOriginal" {
			if resp["content"] != nil || headers["Content-Range"] == nil {
				t.Error("unsatisfiable range needs Content-Range and an empty body")
			}
			continue
		}
		if status == "302" || status == "204" {
			if resp["content"] != nil {
				t.Errorf("%s should have no body", status)
			}
			if (account || album) && status == "204" {
				continue
			}
			name := "X-Change-Set"
			if status == "302" {
				name = "Location"
			} else if !businessWrite {
				name = "Set-Cookie"
			}
			header, _ := d.resolve(t, obj(t, headers[name]), "")
			d.checkExample(t, header)
			continue
		}
		typ := "application/json"
		if status == "200" || status == "206" {
			switch op["operationId"] {
			case "downloadAlbumOriginal":
				typ = "application/octet-stream"
			case "getAlbumThumb", "getAlbumPreview":
				typ = "image/jpeg"
			case "downloadAlbum":
				typ = "application/zip"
			case "exportExpensesCSV":
				typ = "text/csv"
			case "getAttachmentContent":
				d.checkExample(t, obj(t, obj(t, resp["content"])["application/pdf"]))
				d.checkExample(t, obj(t, obj(t, resp["content"])["image/png"]))
				typ = "image/jpeg"
			case "getAttachmentThumbnail":
				typ = "image/jpeg"
			case "getPublicPhoto", "feedbackScreenshot":
				d.checkExample(t, obj(t, obj(t, resp["content"])["image/png"]))
				typ = "image/jpeg"
			case "exportBook":
				d.checkExample(t, obj(t, obj(t, resp["content"])["application/zip"]))
				typ = "text/markdown"
			}
		}
		media := obj(t, obj(t, resp["content"])[typ])
		d.checkExample(t, media)
		if strings.HasPrefix(status, "4") || strings.HasPrefix(status, "5") {
			d.checkErrors(t, status, media, found)
		}
	}
	return found
}

var codes = map[string][]string{
	"400": {"invalid_request"}, "401": {"unauthenticated"}, "403": {"forbidden", "human_only"},
	"404": {"not_found"}, "405": {"method_not_allowed"}, "409": {"book_archived", "version_conflict", "needs_second_approval"},
	"410": {"feedback_gone"}, "413": {"payload_too_large"}, "422": {"rule_violation"}, "429": {"rate_limited"}, "500": {"internal"},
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
		var target string
		if _, composed := branch["allOf"]; composed {
			base, specific := d.specialization(t, branch, "VersionConflict")
			details := obj(t, obj(t, specific["properties"])["details"])
			current := obj(t, obj(t, details["properties"])["current"])
			ref, _ := current["$ref"].(string)
			var local bool
			if target, local = strings.CutPrefix(ref, schemas); !local {
				t.Fatalf("version conflict must name a current entity, got %q", ref)
			}
			branch = base
		}
		props := obj(t, branch["properties"])
		code, _ := obj(t, props["code"])["const"].(string)
		schema := obj(t, media["schema"])["$ref"]
		albumError := status == "409" && ((code == "album_full" || code == "upload_reservation_limit") && schema == schemas+"AlbumQuotaError" ||
			code == "download_in_progress" && schema == schemas+"AlbumDownloadConflictError" ||
			code == "preview_not_ready" && schema == schemas+"AlbumCoverTargetConflictError") ||
			status == "429" && schema == schemas+"AlbumTransferError" && (code == "album_busy" || code == "upload_in_progress" || code == "download_limit") ||
			status == "422" && (code == "unsupported_album_file" && schema == schemas+"AlbumContentError" ||
				code == "checksum_mismatch" && (schema == schemas+"AlbumMismatchError" || schema == schemas+"AlbumContentError") ||
				code == "video_not_supported" && (schema == schemas+"AlbumVideoError" || schema == schemas+"AlbumContentError"))
		duplicate := status == "422" && code == "transfer_already_sent" && schema == schemas+"MarkTransferError"
		if !albumError && !duplicate && !slices.Contains(codes[status], code) {
			t.Errorf("HTTP %s cannot return %q", status, code)
		}
		if (code == "version_conflict") != (target != "") {
			t.Fatalf("version conflicts must specialize details.current, got %s and %q", code, target)
		}
		found[code] = target
	}
}
