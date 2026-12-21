//go:build integration

package contract_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func TestB7SDKSourcePolicyAndFetchFailureStayDistinctAndPrivate(t *testing.T) {
	v := visit(t)
	var calls atomic.Int32
	v.files.ServeExamplePhotos(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.UserAgent() != "TravelPaper/1.0.0 (https://github.com/Nanako1900/TravelPaper)" {
			t.Error("missing project identification")
		}
		w.Header().Set("X-Example", "private-header")
		http.Error(w, "private-response", http.StatusForbidden)
	})
	for _, tool := range []string{"add_photo", "attach_file", "apply_changes"} {
		for _, tc := range []struct{ name, url, reason string }{
			{"invalid", "http://example.com/day.png", "source_url_not_allowed"},
			{"invalid escape", "https://example.com/day.png?q=%", "source_url_not_allowed"},
			{"blocked", "https://127.0.0.1/day.png", "source_url_not_allowed"},
			{"refused", "https://example.com/day.png?ref=private-query", "source_fetch_failed"},
		} {
			t.Run(tool+"/"+tc.name, func(t *testing.T) {
				args := obj(t, linkedPhoto("day", planDate, "day")["arguments"])
				args["book_id"], args["source_url"] = v.book, tc.url
				switch tool {
				case "attach_file":
					args = object{"book_id": v.book, "filename": "day.png", "mime": "image/png", "source_url": tc.url}
				case "apply_changes":
					args = object{"book_id": v.book, "ops": []any{planOp("add_photo", args)}}
				}
				got := v.tool(t, tool, args, "invalid_request")
				want := object{"fields": []any{"source_url"}, "reason": tc.reason}
				if tool == "apply_changes" {
					want["op_index"] = float64(0)
				}
				if tc.reason == "source_fetch_failed" {
					want["hint"] = "try data_base64"
				}
				if !reflect.DeepEqual(got, object{"error": object{"code": "invalid_request", "message": "invalid request", "details": want}}) {
					t.Fatalf("expected only the safe details for %s", tc.reason)
				}
			})
		}
	}
	if calls.Load() != 3 {
		t.Fatalf("source saw %d requests, want only the three allowed URLs", calls.Load())
	}
	b4Objects(t, v.site, 0)
	v.cleanLogs(t)
	for _, private := range []string{"private-query", "private-header", "private-response"} {
		if strings.Contains(v.logs.String(), private) {
			t.Error("source request or response leaked to logs")
		}
	}
}

func TestB7SDKBatchFailureIdentifiesOriginalOperationAndRollsBack49Steps(t *testing.T) {
	v := visit(t)
	item := planOp("add_item", object{"date": planDate, "title": "星原"})
	ops := slices.Repeat([]object{item}, 49)
	setDay := planOp("set_day", object{"date": planDate, "version": 0, "city": "雾川"})
	ops[0], ops[36] = setDay, setDay
	args := object{"book_id": v.book, "ops": ops}
	got := v.tool(t, "apply_changes", args, "version_conflict")
	details := obj(t, obj(t, got["error"])["details"])
	wantFields(t, details, object{"op_index": 36})
	wantFields(t, obj(t, details["current"]), object{"version": 0, "item_count": 0})
	day := v.tool(t, "get_day", object{"book_id": v.book, "date": planDate}, "")
	rowsOf(t, day, "items", 0)
	wantFields(t, obj(t, day["day"]), object{"version": 0})
	ops[36] = item
	wantFields(t, v.tool(t, "apply_changes", args, ""), object{"status": "held"})
	rowsOf(t, v.tool(t, "get_day", object{"book_id": v.book, "date": planDate}, ""), "items", 0)
	t.Log("49 ops, version_conflict at op_index=36, current.version=0, no writes. Corrected batch held.")
	v.cleanLogs(t)
}

func TestB7SDKBatchIndexCoversValidationReferencesAndPhotoPreflight(t *testing.T) {
	v := visit(t)
	seen := tripPhotoSource(t, v)
	item := planItem(planDate, "view", "sight", "星原", object{"kind": "period", "label": "noon"})
	photo := linkedPhoto("item", "$view", "view")
	art := linkedPhoto("item", "$view", "art")
	obj(t, art["arguments"])["origin"] = "ai_generated"
	inline := linkedPhoto("day", planDate, "day")
	obj(t, inline["arguments"])["data_base64"] = "!!!!"
	tooMany := append([]object{item}, slices.Repeat([]object{photo}, 17)...)
	for _, tc := range []struct {
		name, code string
		ops        []object
		at         int
		want       object
	}{
		{"schema", "invalid_request", []object{item, planOp("add_item", object{"date": planDate, "title": "星原", "private-key": "private-input"})}, 1, object{"fields": []any{"ops"}}},
		{"integer", "invalid_request", []object{item, planOp("set_day", object{"version": json.Number("1.5"), "city": "雾川", "date": planDate})}, 1, object{"fields": []any{"ops"}}},
		{"human", "human_only", []object{item, planOp("confirm_transfer", object{})}, 1, object{}},
		{"reference", "invalid_request", []object{photo, item}, 0, object{"fields": []any{"ops[0]"}}},
		{"book", "invalid_request", []object{item, planOp("add_item", object{"date": planDate, "title": "星原", "book_id": v.member})}, 1, object{"fields": []any{"book_id"}}},
		{"bytes", "invalid_request", []object{item, inline}, 1, object{"fields": []any{"data_base64"}}},
		{"photo count", "invalid_request", tooMany, 17, object{"fields": []any{"ops"}}},
		{"preflight", "rule_violation", []object{item, photo, art}, 2, object{"rule": "photo_origin_restricted"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := v.tool(t, "apply_changes", object{"book_id": v.book, "ops": tc.ops}, tc.code)
			tc.want["op_index"] = float64(tc.at)
			if !reflect.DeepEqual(obj(t, result["error"])["details"], tc.want) {
				t.Fatalf("want only the original operation index %d and safe error details", tc.at)
			}
		})
	}
	if seen.Load() != 0 {
		t.Fatal("download started before validation finished")
	}
	rowsOf(t, v.tool(t, "get_day", object{"book_id": v.book, "date": planDate}, ""), "items", 0)
	b4Objects(t, v.site, 0)
	v.cleanLogs(t)
}

func TestB7SDKNoOperationIndexForBatchEnvelopeOrStandaloneUpload(t *testing.T) {
	v := visit(t)
	seen := tripPhotoSource(t, v)
	photo := linkedPhoto("item", v.member, "day")
	for name, args := range map[string]object{
		"apply_changes": {"book_id": v.book, "ops": []object{photo}, "summary": " "},
		"add_photo":     obj(t, photo["arguments"]),
	} {
		args["book_id"] = v.book
		code := map[string]string{"apply_changes": "invalid_request", "add_photo": "not_found"}[name]
		result := v.tool(t, name, args, code)
		if _, ok := obj(t, obj(t, result["error"])["details"])["op_index"]; ok {
			t.Fatalf("invented an operation for %s", name)
		}
	}
	if seen.Load() != 0 {
		t.Fatal("invalid request started a download")
	}
	v.cleanLogs(t)
}
