package server

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSiteVersion(t *testing.T) {
	s, err := New("", "", slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	if err != nil {
		t.Fatal(err)
	}
	original := buildCommit
	t.Cleanup(func() { buildCommit = original })
	for raw, want := range map[string]string{"": "unknown", "bad": "unknown", "0123456789ab": "0123456789ab", "0123456789ab" + strings.Repeat("c", 28): "0123456789ab"} {
		buildCommit = raw
		w := httptest.NewRecorder()
		s.Handler.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "GET", "/api/v1/version", nil))
		if w.Code != 200 || w.Body.String() != `{"commit":"`+want+`"}` {
			t.Fatalf("unexpected result %d %s", w.Code, w.Body.String())
		}
	}
}
