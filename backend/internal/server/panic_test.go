package server

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

type panicEndpoint struct{ value any }

func (p panicEndpoint) handle(*http.Request) (Result, error) {
	panic(p.value)
}

func TestPanicLogsTypeAndStackWithoutValue(t *testing.T) {
	private := rand.Text()
	for _, tc := range []struct {
		name  string
		value any
	}{
		{"string", private},
		{"slice", []string{private}},
		{"wrapped abort", fmt.Errorf("%s: %w", private, http.ErrAbortHandler)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, logs := newTestServer(t, "", nil, func(routes *Routes) {
				routes.Handle("GET", "/panic", panicEndpoint{tc.value}.handle)
			})
			w := request(s, "GET", "/panic")
			checkJSON(t, w, 500, `{"error":{"code":"internal","message":"internal error","details":{}}}`)
			id := w.Header().Get("X-Request-ID")
			if id == "" || strings.Contains(logs.String()+w.Body.String(), private) {
				t.Fatal("missing request ID or leaked panic value")
			}
			checkLogLines(t, logs, id, 500, []string{"handler panic", "operation failed", "access"})
			var entry struct {
				PanicType string `json:"panic_type"`
				Stack     string `json:"stack"`
			}
			if err := json.NewDecoder(logs).Decode(&entry); err != nil {
				t.Fatal(err)
			}
			if want := reflect.TypeOf(tc.value).String(); entry.PanicType != want {
				t.Errorf("panic_type = %q, want %q", entry.PanicType, want)
			}
			if !strings.Contains(entry.Stack, ".panicEndpoint.handle(") || !strings.Contains(entry.Stack, "panic_test.go:") {
				t.Error("stack is missing the panicking endpoint or its source location")
			}
		})
	}
}

func TestAbortHandlerRepanicsWithoutResponseOrLogs(t *testing.T) {
	s, logs := newTestServer(t, "", nil, func(routes *Routes) {
		routes.Handle("GET", "/abort", panicEndpoint{http.ErrAbortHandler}.handle)
	})
	var w httptest.ResponseRecorder
	defer func() {
		if got := recover(); got != any(http.ErrAbortHandler) {
			t.Errorf("recovered %T, want http.ErrAbortHandler", got)
		}
		if w.Code != 0 || logs.Len() != 0 {
			t.Errorf("abort wrote HTTP status %d and %d log bytes", w.Code, logs.Len())
		}
	}()
	s.Handler.ServeHTTP(&w, httptest.NewRequestWithContext(t.Context(), "GET", "/abort", nil))
}
