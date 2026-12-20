package diagnostic_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

func TestAtPreservesNilAndDomainCause(t *testing.T) {
	if diagnostic.At("changes", "apply", nil) != nil {
		t.Fatal("success became an error")
	}
	domain := &core.Error{Code: core.VersionConflict, Current: map[string]int{"version": 2}}
	err := diagnostic.At("changes", "apply", diagnostic.At("members", "rename", domain))
	var step *diagnostic.StepError
	var got *core.Error
	if !errors.As(err, &step) || step.Module != "changes" || step.Step != "apply" || err.Error() != "apply" {
		t.Fatal("missing outer step or exposed cause")
	}
	if !errors.As(err, &got) || got != domain || !errors.Is(err, domain) {
		t.Fatal("lost the original domain error")
	}
}

func TestNestedBusinessFailureLogsOnlySafeStepsAndCauseForRequest(t *testing.T) {
	private := rand.Text()
	pg := &pgconn.PgError{Code: "42P01", Position: 7, Message: private, Detail: private}
	for _, tc := range []struct {
		name  string
		cause error
		want  map[string]any
	}{
		{"deadline", context.DeadlineExceeded, map[string]any{
			"msg": "operation failed", "reason": "deadline exceeded", "error_type": fmt.Sprintf("%T", context.DeadlineExceeded),
		}},
		{"postgres", pg, map[string]any{
			"msg": "database error", "sqlstate": "42P01", "db_message": "undefined table", "position": float64(7),
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inner := diagnostic.At("members", "load member", fmt.Errorf("%s: %w", private, tc.cause))
			other := diagnostic.At("other", "unrelated", errors.New(private))
			failure := diagnostic.At("changes", "apply", errors.Join(other, inner))
			line := loggedRequestFailure(t, failure, private)
			tc.want["operation"] = "handle request"
			tc.want["module"] = "changes"
			tc.want["step"] = "apply"
			tc.want["modules"] = []any{"changes", "members"}
			tc.want["steps"] = []any{"apply", "load member"}
			for key, want := range tc.want {
				if !reflect.DeepEqual(line[key], want) {
					t.Errorf("%s = %v, want %v", key, line[key], want)
				}
			}
		})
	}
}

func loggedRequestFailure(t *testing.T, failure error, private string) map[string]any {
	t.Helper()
	var logs bytes.Buffer
	logger := diagnostic.New(&logs, slog.LevelInfo, "", "")
	srv, err := server.New("", "", logger, nil, func(r *server.Routes) {
		r.Handle("POST", "/example", func(*http.Request) (server.Result, error) {
			return server.Result{}, failure
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), "POST", "/example", strings.NewReader(private))
	req.Header.Set("Authorization", "Bearer "+private)
	req.Header.Set("Cookie", "session="+private)
	srv.Handler.ServeHTTP(w, req)
	if strings.Contains(logs.String()+w.Body.String(), private) {
		t.Fatal("private data reached the log or response")
	}
	if w.Code != 500 || w.Body.String() != `{"error":{"code":"internal","message":"internal error","details":{}}}` {
		t.Fatal("expected generic internal error response")
	}
	var line map[string]any
	if err := json.NewDecoder(&logs).Decode(&line); err != nil {
		t.Fatal(err)
	}
	if id := w.Header().Get("X-Request-ID"); id == "" || line["request_id"] != id {
		t.Fatal("failure did not carry the response request ID")
	}
	return line
}
