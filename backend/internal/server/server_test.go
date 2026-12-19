package server

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/config"
)

type fakePinger struct{ err error }

func (f fakePinger) PingContext(context.Context) error { return f.err }

func testConfig(staticDir string) config.Config {
	return config.Config{DatabaseURL: "postgres://example", SessionSecret: "local-secret", AuthMode: "dev", Environment: "development", ListenAddr: ":8080", StaticDir: staticDir}
}

func TestHealthzIncludesRequestIDAndJSON(t *testing.T) {
	handler := New(testConfig(""), fakePinger{}, slog.New(slog.NewTextHandler(httptest.NewRecorder(), nil))).Handler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/healthz", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if response.Header().Get("X-Request-ID") == "" {
		t.Fatal("missing request id")
	}
	if !strings.Contains(response.Body.String(), `"status":"ok"`) {
		t.Fatalf("body = %q", response.Body.String())
	}
}

func TestReadyzReturns503WithoutDatabase(t *testing.T) {
	handler := New(testConfig(""), nil, slog.New(slog.NewTextHandler(httptest.NewRecorder(), nil))).Handler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/readyz", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", response.Code)
	}
	if !strings.Contains(response.Body.String(), `"code":"internal"`) {
		t.Fatalf("body = %q", response.Body.String())
	}
}

func TestReadyzPingsDatabase(t *testing.T) {
	handler := New(testConfig(""), fakePinger{}, slog.New(slog.NewTextHandler(httptest.NewRecorder(), nil))).Handler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/readyz", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
}

func TestStaticHandlerFallsBackToIndex(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<main>example</main>"), 0o600); err != nil {
		t.Fatal(err)
	}
	handler := New(testConfig(dir), fakePinger{}, slog.New(slog.NewTextHandler(httptest.NewRecorder(), nil))).Handler()
	req := httptest.NewRequest(http.MethodGet, "/some/client/route", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "example") {
		t.Fatalf("status = %d body = %q", response.Code, response.Body.String())
	}
}
