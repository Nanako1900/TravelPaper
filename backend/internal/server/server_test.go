package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

type pingFunc func(context.Context) error

func (f pingFunc) Ping(ctx context.Context) error { return f(ctx) }

func newTestServer(t *testing.T, root string, db Pinger, modules ...func(*Routes)) (*http.Server, *bytes.Buffer) {
	t.Helper()
	var logs bytes.Buffer
	logger := diagnostic.New(&logs, slog.LevelDebug, "", "")
	s, err := New("127.0.0.1:8080", root, logger, db, modules...)
	if err != nil {
		t.Fatal(err)
	}
	return s, &logs
}

func request(s *http.Server, method, target string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.Handler.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), method, target, nil))
	return w
}

func checkJSON(t *testing.T, w *httptest.ResponseRecorder, status int, expected string) {
	t.Helper()
	if w.Code != status || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("got %d %s, want %d application/json", w.Code, w.Header().Get("Content-Type"), status)
	}
	var got, want any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(expected), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("body = %s, want %s", w.Body, expected)
	}
}

func TestProbesOnlyReadinessPingsWithDeadline(t *testing.T) {
	n := 0
	db := pingFunc(func(ctx context.Context) error {
		n++
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 2*time.Second || ctx.Err() != nil {
			t.Error("expected an active ping timeout of at most 2s")
		}
		return nil
	})
	s, _ := newTestServer(t, "", db)
	checkJSON(t, request(s, "GET", "/api/v1/healthz"), 200, `{"status":"ok"}`)
	if n != 0 {
		t.Fatalf("liveness pinged database %d times", n)
	}
	checkJSON(t, request(s, "GET", "/api/v1/readyz"), 200, `{"status":"ok"}`)
	if n != 1 {
		t.Fatalf("readiness pinged database %d times", n)
	}
}

func TestRequestIDOnEveryLogLineAndResponse(t *testing.T) {
	private := rand.Text()
	s, logs := newTestServer(t, "", pingFunc(func(context.Context) error {
		return errors.New(private)
	}), func(routes *Routes) {
		routes.Handle("POST", "/api/v1/test/{token}", func(r *http.Request) (Result, error) {
			Logger(r).Info("module")
			return Result{}, errors.New(private)
		})
	})
	seen := map[string]bool{}
	for _, tt := range []struct {
		method, path string
		status       int
		messages     []string
	}{
		{"GET", "/api/v1/healthz", 200, []string{"access"}},
		{"GET", "/api/v1/readyz", 503, []string{"operation failed", "access"}},
		{"POST", "/api/v1/test/" + private, 500, []string{"module", "operation failed", "access"}},
		{"GET", "/api/v1/" + private, 404, []string{"access"}},
	} {
		logs.Reset()
		r := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path+"?key="+private, strings.NewReader(private))
		r.Header.Set("Authorization", "Bearer "+private)
		r.Header.Set("Cookie", "session="+private)
		r.Header.Set("X-Request-ID", private)
		w := httptest.NewRecorder()
		s.Handler.ServeHTTP(w, r)
		id := w.Header().Get("X-Request-ID")
		if !regexp.MustCompile("^[a-f0-9]{32}$").MatchString(id) || seen[id] {
			t.Fatalf("invalid or repeated request ID %q", id)
		}
		seen[id] = true
		if strings.Contains(logs.String()+w.Body.String(), private) {
			t.Fatal("private input reached log or response")
		}
		if w.Code != tt.status {
			t.Fatalf("status = %d, want %d", w.Code, tt.status)
		}
		checkLogLines(t, logs, id, tt.status, tt.messages)
	}
}

func checkLogLines(t *testing.T, logs *bytes.Buffer, id string, status int, messages []string) {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	if len(lines) != len(messages) {
		t.Fatalf("got %d log lines, want %d", len(lines), len(messages))
	}
	for i, msg := range messages {
		line := lines[i]
		var fields map[string]any
		if err := json.Unmarshal([]byte(line), &fields); err != nil {
			t.Fatal(err)
		}
		if fields["request_id"] != id || fields["msg"] != msg {
			t.Errorf("want %q for request %q, got %s", msg, id, line)
		}
		if msg == "access" && fields["status"] != float64(status) {
			t.Errorf("access log status = %v, want %d", fields["status"], status)
		}
	}
}

func TestRedactionDoesNotCorruptAccessLogMetadata(t *testing.T) {
	var logs bytes.Buffer
	dsn := "postgres://" + url.UserPassword("local", string('a')).String() + "@localhost/test"
	logger := diagnostic.New(&logs, slog.LevelInfo, dsn, "")
	s, err := New("", "", logger, nil)
	if err != nil {
		t.Fatal(err)
	}
	w := request(s, "GET", "/api/v1/healthz")
	checkLogLines(t, &logs, w.Header().Get("X-Request-ID"), 200, []string{"access"})
}

func TestRoutingErrorsAndReadinessFailure(t *testing.T) {
	s, _ := newTestServer(t, "", pingFunc(func(context.Context) error { return errors.New("private") }))
	checkJSON(t, request(s, "GET", "/absent"), 404, `{"error":{"code":"not_found","message":"not found","details":{}}}`)
	w := request(s, "POST", "/api/v1/readyz")
	checkJSON(t, w, 405, `{"error":{"code":"method_not_allowed","message":"method not allowed","details":{}}}`)
	if w.Header().Get("Allow") != "GET, HEAD" {
		t.Fatalf("unexpected Allow header %q", w.Header().Get("Allow"))
	}
	checkJSON(t, request(s, "GET", "/api/v1/readyz"), 503, `{"error":{"code":"unavailable","message":"service unavailable","details":{}}}`)
}

func TestPanicReturnsInternalAndLogsSameRequestID(t *testing.T) {
	private := rand.Text()
	s, logs := newTestServer(t, "", nil, func(routes *Routes) {
		routes.Handle("GET", "/panic", func(*http.Request) (Result, error) {
			panic(private)
		})
	})
	w := request(s, "GET", "/panic")
	checkJSON(t, w, 500, `{"error":{"code":"internal","message":"internal error","details":{}}}`)
	id := w.Header().Get("X-Request-ID")
	if id == "" || strings.Contains(logs.String(), private) {
		t.Fatal("missing ID or leaked panic")
	}
	checkLogLines(t, logs, id, 500, []string{"handler panic", "operation failed", "access"})
}

func TestModuleRoutesDispatchByMethodAndConvertWrappedErrors(t *testing.T) {
	s, _ := newTestServer(t, "", nil, func(routes *Routes) {
		routes.Handle("GET", "/example/{id}", func(r *http.Request) (Result, error) {
			return Result{Body: r.PathValue("id")}, nil
		})
		routes.Handle("PATCH", "/example/{id}", func(*http.Request) (Result, error) {
			return Result{}, fmt.Errorf("private: %w", &core.Error{Code: core.VersionConflict, Current: map[string]int{"version": 3}})
		})
		routes.Handle("DELETE", "/example/{id}", func(*http.Request) (Result, error) {
			return Result{Status: http.StatusNoContent, Header: http.Header{"X-Change-Set": {"example"}}}, nil
		})
	})
	checkJSON(t, request(s, "GET", "/example/abc"), 200, `"abc"`)
	checkJSON(t, request(s, "PATCH", "/example/abc"), 409,
		`{"error":{"code":"version_conflict","message":"version conflict","details":{"current":{"version":3}}}}`)
	w := request(s, "DELETE", "/example/abc")
	if w.Code != 204 || w.Body.Len() != 0 || w.Header().Get("X-Change-Set") != "example" {
		t.Fatalf("expected empty 204 with change set, got %d %v %v", w.Code, w.Body, w.Header())
	}
	w = request(s, "POST", "/example/abc")
	checkJSON(t, w, 405, `{"error":{"code":"method_not_allowed","message":"method not allowed","details":{}}}`)
	if got := w.Header().Get("Allow"); got != "DELETE, GET, HEAD, PATCH" {
		t.Errorf("Allow = %q, want all registered methods and implicit HEAD", got)
	}
}

func TestTimeoutsAndRequestLimits(t *testing.T) {
	called := 0
	s, _ := newTestServer(t, "", nil, func(routes *Routes) {
		routes.Handle("POST", "/size", func(r *http.Request) (Result, error) {
			called++
			n, err := io.Copy(io.Discard, r.Body)
			return Result{Body: n}, err
		})
	})
	if s.ReadHeaderTimeout != 5*time.Second || s.ReadTimeout != 15*time.Second ||
		s.WriteTimeout != 30*time.Second || s.IdleTimeout != time.Minute || s.MaxHeaderBytes != 32768 {
		t.Error("HTTP timeouts or header limits missing")
	}
	for _, chunked := range []bool{false, true} {
		for _, size := range []int{1048576, 1048577} {
			r := httptest.NewRequestWithContext(t.Context(), "POST", "/size", strings.NewReader(strings.Repeat("x", size)))
			if chunked {
				r.ContentLength = -1
			}
			w := httptest.NewRecorder()
			s.Handler.ServeHTTP(w, r)
			if size == 1048576 {
				checkJSON(t, w, 200, "1048576")
			} else {
				checkJSON(t, w, 413, `{"error":{"code":"payload_too_large","message":"request body too large","details":{"fields":["body"]}}}`)
			}
		}
	}
	if called != 2 {
		t.Errorf("handler called %d times, want 2", called)
	}
}

func TestStatusWriterUnwrapAllowsStreaming(t *testing.T) {
	w := httptest.NewRecorder()
	sw := &statusWriter{ResponseWriter: w}
	if sw.Unwrap() != w {
		t.Fatal("Unwrap did not return original writer")
	}
	if err := http.NewResponseController(sw).Flush(); err != nil || !w.Flushed {
		t.Fatalf("flush blocked: %v", err)
	}
}
