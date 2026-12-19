package server

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

const tooLarge = `{"error":{"code":"payload_too_large","message":"request body too large","details":{"fields":["body"]}}}`

func TestMethodBodyLimitsBeforeDispatch(t *testing.T) {
	s, calls := bodyServer(t)
	for _, tc := range []struct {
		method, target string
		limit          int
	}{
		{"POST", "/files/1", 1<<20 + 2},
		{"PUT", "/files/1", 4},
		{"PUT", "/files/preview", 2},
		{"PATCH", "/files/1", 1 << 20},
	} {
		for _, chunked := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s%s/chunked=%t", tc.method, tc.target, chunked), func(t *testing.T) {
				for _, size := range []int{tc.limit, tc.limit + 1} {
					*calls = 0
					w := sendBody(t, s, tc.method, tc.target, size, chunked)
					if size > tc.limit {
						checkJSON(t, w, 413, tooLarge)
						if *calls != 0 {
							t.Fatal("oversized body reached the handler")
						}
					} else {
						checkJSON(t, w, 200, fmt.Sprint(size))
						if *calls != 1 {
							t.Fatalf("handler called %d times, want once", *calls)
						}
					}
				}
			})
		}
	}
}

func bodyServer(t *testing.T) (*http.Server, *int) {
	t.Helper()
	called := new(int)
	count := func(r *http.Request) (Result, error) {
		*called++
		n, err := io.Copy(io.Discard, r.Body)
		return Result{Body: n}, err
	}
	raw := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		result, err := count(r)
		if err != nil {
			WriteError(w, r, err)
			return
		}
		writeResult(w, r, result)
	})
	s, _ := newTestServer(t, "", nil, func(routes *Routes) {
		routes.HandleRaw("POST", "/files/{id}", raw, Limits{MaxBody: 1<<20 + 2})
		routes.HandleWithLimits("PUT", "/files/{id}", count, Limits{MaxBody: 4})
		routes.HandleRaw("PUT", "/files/preview", raw, Limits{MaxBody: 2})
		routes.HandleRaw("PATCH", "/files/{id}", raw, Limits{})
	})
	return s, called
}

func sendBody(t *testing.T, s *http.Server, method, target string, size int, chunked bool) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(strings.Repeat("x", size)))
	if chunked {
		r.ContentLength = -1
	}
	w := httptest.NewRecorder()
	s.Handler.ServeHTTP(w, r)
	if w.Header().Get(requestIDHeader) == "" {
		t.Fatal("request ID missing")
	}
	return w
}

func TestUnknownLengthReadFailureDoesNotReachRawHandler(t *testing.T) {
	private := rand.Text()
	s, logs := newTestServer(t, "", nil, func(routes *Routes) {
		routes.HandleRaw("POST", "/files", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			t.Fatal("read failure reached handler")
		}), Limits{MaxBody: 4})
	})
	w := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(t.Context(), "POST", "/files", iotest.ErrReader(errors.New(private)))
	s.Handler.ServeHTTP(w, r)
	checkJSON(t, w, 400, `{"error":{"code":"invalid_request","message":"invalid request","details":{"fields":["body"]}}}`)
	if strings.Contains(logs.String()+w.Body.String(), private) {
		t.Fatal("private reader error leaked")
	}
}

type deadlineWriter struct {
	*httptest.ResponseRecorder
	calls    int
	deadline time.Time
	err      error
}

func (w *deadlineWriter) SetWriteDeadline(deadline time.Time) error {
	w.calls++
	w.deadline = deadline
	return w.err
}

func TestRouteWriteDeadlineAndHEADInheritance(t *testing.T) {
	raw := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	s, _ := newTestServer(t, "", nil, func(routes *Routes) {
		routes.HandleRaw("GET", "/files/{id}", raw, Limits{WriteTimeout: time.Minute, MaxBody: 3})
		routes.HandleWithLimits("POST", "/files/{id}", healthy, Limits{WriteTimeout: time.Second})
		routes.HandleRaw("GET", "/stream", raw, Limits{WriteTimeout: -1})
		routes.HandleRaw("HEAD", "/stream", raw, Limits{WriteTimeout: 2 * time.Second})
		routes.Handle("GET", "/default", healthy)
	})
	for _, tc := range []struct {
		method, path string
		want         time.Duration
		status       int
	}{
		{"GET", "/files/1", time.Minute, 204},
		{"HEAD", "/files/1", time.Minute, 204},
		{"POST", "/files/1", time.Second, 200},
		{"GET", "/stream", -1, 204},
		{"HEAD", "/stream", 2 * time.Second, 204},
		{"GET", "/default", 0, 200},
		{"DELETE", "/files/1", 0, 405},
		{"GET", "/missing", 0, 404},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			w := &deadlineWriter{ResponseRecorder: httptest.NewRecorder()}
			start := time.Now()
			s.Handler.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil))
			end := time.Now()
			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d", w.Code, tc.status)
			}
			checkDeadline(t, s, w, start, end, tc.want)
		})
	}
	if w := sendBody(t, s, "HEAD", "/files/1", 4, true); w.Code != 413 || w.Body.Len() != 0 {
		t.Fatal("implicit HEAD did not enforce GET body limit without a response body")
	}
}

func checkDeadline(t *testing.T, s *http.Server, w *deadlineWriter, start, end time.Time, want time.Duration) {
	t.Helper()
	switch {
	case want == 0:
		if w.calls != 0 || s.WriteTimeout != 30*time.Second {
			t.Fatal("default should keep the server's 30s write timeout")
		}
	case want < 0:
		if w.calls != 1 || !w.deadline.IsZero() {
			t.Fatal("stream did not clear the write deadline")
		}
	default:
		if w.calls != 1 || w.deadline.Before(start.Add(want)) || w.deadline.After(end.Add(want)) {
			t.Fatalf("deadline set %d times to %v, want once at +%v", w.calls, w.deadline, want)
		}
	}
}

func TestWriteDeadlineFailureIsPrivateAndStopsDispatch(t *testing.T) {
	private := rand.Text()
	s, logs := newTestServer(t, "", nil, func(routes *Routes) {
		routes.HandleRaw("GET", "/stream", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			t.Fatal("handler ran after a transport failure")
		}), Limits{WriteTimeout: -1})
	})
	w := &deadlineWriter{ResponseRecorder: httptest.NewRecorder(), err: errors.New(private)}
	s.Handler.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "GET", "/stream", nil))
	checkJSON(t, w.ResponseRecorder, 500, `{"error":{"code":"internal","message":"internal error","details":{}}}`)
	checkFailure(t, logs, w.ResponseRecorder, "/stream", "server", "set write deadline", "unexpected failure", private)
}

func TestRegistrationRejectsInvalidAndDuplicateRoutes(t *testing.T) {
	raw := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	for name, register := range map[string]func(*Routes){
		"nil endpoint": func(r *Routes) { r.HandleWithLimits("GET", "/files", nil, Limits{}) },
		"nil handler":  func(r *Routes) { r.HandleRaw("GET", "/files", nil, Limits{}) },
		"negative body limit": func(r *Routes) {
			r.HandleRaw("POST", "/files", raw, Limits{MaxBody: -1})
		},
		"duplicate raw and JSON": func(r *Routes) {
			r.HandleRaw("GET", "/files", raw, Limits{})
			r.Handle("GET", "/files", healthy)
		},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				want := "invalid or duplicate route"
				if name == "nil endpoint" {
					want = "nil endpoint"
				}
				if got := recover(); got != want {
					t.Errorf("registration panic = %v, want %q", got, want)
				}
			}()
			newTestServer(t, "", nil, register)
		})
	}
}
