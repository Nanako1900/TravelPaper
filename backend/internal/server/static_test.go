package server

import (
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func staticRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, data := range map[string]string{
		"index.html": "<main>app</main>",
		"app.js":     "static",
		".env":       "private",
		"api":        "reserved",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestSPAOnlyServesGETAndHEADOutsideReservedPaths(t *testing.T) {
	s, _ := newTestServer(t, staticRoot(t), nil)
	for _, tt := range []struct {
		method, path, body string
	}{
		{"GET", "/", "<main>app</main>"},
		{"GET", "/books/example?x=1", "<main>app</main>"},
		{"GET", "/books/example/", "<main>app</main>"},
		{"GET", "/apiary", "<main>app</main>"},
		{"GET", "/app.js", "static"},
		{"HEAD", "/app.js", ""},
		{"HEAD", "/books/example", ""},
	} {
		w := request(s, tt.method, tt.path)
		if w.Code != 200 || w.Body.String() != tt.body || w.Header().Get("X-Request-ID") == "" {
			t.Errorf("%s %s = %d %q, want 200 %q and a request ID", tt.method, tt.path, w.Code, w.Body, tt.body)
		}
	}
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
		for _, path := range []string{"/", "/books/example", "/app.js"} {
			assertNotFound(t, s, method, path)
		}
	}
	for _, path := range []string{"/api", "/auth", "/oauth", "/mcp", "/.well-known"} {
		for _, target := range []string{path, path + "/missing"} {
			assertNotFound(t, s, "GET", target)
			assertNotFound(t, s, "HEAD", target)
		}
	}
	for _, path := range []string{"/assets/missing.js", "/missing.css?v=2", "/.env", "/%2e%2e/private", "/%2Fapi/other"} {
		assertNotFound(t, s, "GET", path)
	}
}

func assertNotFound(t *testing.T, s *http.Server, method, path string) {
	t.Helper()
	w := request(s, method, path)
	if method == "HEAD" {
		if w.Code != 404 || w.Body.Len() != 0 {
			t.Errorf("HEAD %s = %d %q, want 404 without body", path, w.Code, w.Body)
		}
		return
	}
	checkJSON(t, w, 404, `{"error":{"code":"not_found","message":"not found","details":{}}}`)
}

func TestStaticFilesCannotEscapeRoot(t *testing.T) {
	root := staticRoot(t)
	outside := filepath.Join(t.TempDir(), "private.txt")
	if err := os.WriteFile(outside, []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link.txt")); err != nil {
		t.Fatal(err)
	}
	s, _ := newTestServer(t, root, nil)
	assertNotFound(t, s, "GET", "/link.txt")
}

func TestStaticDirMustContainIndex(t *testing.T) {
	if _, err := New("", t.TempDir(), slog.Default(), nil); err == nil || err.Error() != "open STATIC_DIR/index.html" {
		t.Fatalf("missing index: %v", err)
	}
}
