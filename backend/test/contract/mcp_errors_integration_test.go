//go:build integration

package contract_test

import (
	"net/http"
	"reflect"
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
