package web

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/server"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
)

func TestAnonymousHTTPChargesMissingLinksBeforeLookupWithoutConsultingSessions(t *testing.T) {
	var logs bytes.Buffer
	a := API{Resolve: func(*http.Request) (session.Principal, error) {
		t.Fatal("public handler resolved a website session")
		return session.Principal{}, nil
	}}
	now := time.Now()
	s, err := server.New("", "", slog.New(slog.NewJSONHandler(&logs, nil)), nil, func(r *server.Routes) { a.publicRoutes(r, func() time.Time { return now }) })
	if err != nil {
		t.Fatal(err)
	}
	attempt := func(ip, suffix string, n, status int) {
		t.Helper()
		url := fmt.Sprintf("/api/v1/public/books/link-test-%d%s", n, suffix)
		req := httptest.NewRequestWithContext(t.Context(), "GET", url, nil)
		req.RemoteAddr = fmt.Sprintf("%s:%d", ip, 1000+n)
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("192.0.2.%d", n))
		req.Header.Set("X-Real-IP", fmt.Sprintf("192.0.2.%d", n))
		req.AddCookie(sessionCookie("sample-session"))
		if n%2 == 1 {
			req.Header.Set("Authorization", "Bearer sample-grant")
		}
		w := httptest.NewRecorder()
		s.Handler.ServeHTTP(w, req)
		h := w.Header()
		if w.Code != status || h.Get("Set-Cookie") != "" || h.Get("X-Robots-Tag") != "noindex" || h.Get("Cache-Control") != "no-store" || h.Get("Referrer-Policy") != "no-referrer" {
			t.Fatalf("request %d at %q returned %d, want %d with public headers", n, suffix, w.Code, status)
		}
		if status == 429 && !strings.Contains(w.Body.String(), `"code":"rate_limited"`) {
			t.Fatal("wrong rate limit error")
		}
	}
	const peerIP = "192.0.2.1"
	for _, tc := range []struct {
		suffix string
		burst  int
	}{{"", 60}, {"/photos/absent", 180}} {
		for n := range tc.burst {
			attempt(peerIP, tc.suffix, n, 404)
		}
		attempt(peerIP, tc.suffix, tc.burst, 429)
		attempt("192.0.2.2", tc.suffix, tc.burst, 404)
	}
	now = now.Add(time.Second)
	attempt(peerIP, "", 1, 404)
	attempt(peerIP, "/photos/absent", 1, 404)
	for _, value := range []string{"link-test-", "sample-grant", "sample-session"} {
		if strings.Contains(logs.String(), value) {
			t.Error("sensitive value in access log")
		}
	}
}
