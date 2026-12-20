package server

import (
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

type uploadWriter struct {
	*httptest.ResponseRecorder
	deadline time.Time
	failure  error
}

func (w *uploadWriter) SetReadDeadline(d time.Time) error { w.deadline = d; return w.failure }

func TestStreamedUploadsDeferReadingAndEnforceBothBodyLimits(t *testing.T) {
	for _, n := range []int{4, 5} {
		for _, chunked := range []bool{false, true} {
			for _, allowed := range []bool{false, true} {
				body := strings.NewReader(strings.Repeat("x", n))
				called := false
				s, _ := newTestServer(t, "", nil, func(r *Routes) {
					r.HandleWithLimits("POST", "/upload", func(req *http.Request) (Result, error) {
						called = true
						if body.Len() != n {
							t.Fatal("body already consumed")
						}
						if !allowed {
							return Result{}, &core.Error{Code: core.Unauthenticated}
						}
						length, err := io.Copy(io.Discard, req.Body)
						if length != 4 {
							t.Fatalf("read %d bytes, want 4", length)
						}
						if err != nil {
							return Result{}, fmt.Errorf("stream: %w", err)
						}
						return Result{Body: length}, nil
					}, Limits{StreamBody: true, MaxBody: 4})
				})
				req := httptest.NewRequestWithContext(t.Context(), "POST", "/upload", body)
				if chunked {
					req.ContentLength = -1
				}
				w := httptest.NewRecorder()
				s.Handler.ServeHTTP(w, req)
				if called != (n <= 4 || chunked) {
					t.Fatalf("wrong dispatch for size=%d chunked=%t", n, chunked)
				}
				switch {
				case n > 4 && (!chunked || allowed):
					checkJSON(t, w, 413, tooLarge)
				case !allowed:
					if w.Code != 401 || body.Len() != n {
						t.Fatalf("unauthenticated: %d, %d bytes left", w.Code, body.Len())
					}
				default:
					checkJSON(t, w, 200, "4")
				}
			}
		}
	}
}

func TestUploadReadDeadlineLimitedToItsMethod(t *testing.T) {
	s, logs := newTestServer(t, "", nil, func(r *Routes) {
		r.HandleWithLimits("POST", "/upload", healthy, Limits{ReadTimeout: time.Minute})
		r.Handle("GET", "/upload", healthy)
	})
	for _, method := range []string{"GET", "POST"} {
		w := &uploadWriter{ResponseRecorder: httptest.NewRecorder()}
		low := time.Now().Add(time.Minute)
		s.Handler.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), method, "/upload", nil))
		if w.Code != 200 || method == "GET" && !w.deadline.IsZero() || method == "POST" && (w.deadline.Before(low) || w.deadline.After(time.Now().Add(time.Minute))) {
			t.Fatalf("%s status %d deadline %v", method, w.Code, w.deadline)
		}
	}
	w := &uploadWriter{ResponseRecorder: httptest.NewRecorder(), failure: fs.ErrInvalid}
	s.Handler.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "POST", "/upload", nil))
	if w.Code != 500 || !strings.Contains(logs.String(), `"step":"set read deadline"`) {
		t.Fatal(w.Code, logs)
	}
}

func TestRejectNegativeReadTimeout(t *testing.T) {
	defer func() {
		if recover() != "invalid or duplicate route" {
			t.Fatal("negative timeout allowed")
		}
	}()
	_, _ = newTestServer(t, "", nil, func(r *Routes) {
		r.HandleWithLimits("POST", "/upload", healthy, Limits{ReadTimeout: -time.Second})
	})
}
