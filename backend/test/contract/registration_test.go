package contract_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/config"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
	"github.com/Nanako1900/TravelPaper/backend/internal/web"
)

// An unsupported method exercises the production method tables without
// entering any handler. Verify every released path, including HEAD via GET.
func TestEveryReleasedOpenAPIMethodIsMounted(t *testing.T) {
	d := load(t)
	app := web.New(changes.New(nil), session.Reader{}, config.Config{AuthMode: "dev"})
	srv, err := server.New("", "", slog.New(slog.NewJSONHandler(io.Discard, nil)), nil, app.Register)
	if err != nil {
		t.Fatal(err)
	}
	param := regexp.MustCompile(`\{[^}]+\}`)
	count := 0
	for path, raw := range obj(t, d.root["paths"]) {
		var expected []string
		for verb, value := range obj(t, raw) {
			if verb == "parameters" || obj(t, obj(t, value)["responses"])["501"] != nil {
				continue
			}
			count++
			expected = append(expected, strings.ToUpper(verb))
			if verb == "get" {
				expected = append(expected, http.MethodHead)
			}
		}
		if len(expected) == 0 {
			continue
		}
		slices.Sort(expected)
		request := httptest.NewRequestWithContext(t.Context(), http.MethodOptions, param.ReplaceAllString(path, "value"), nil)
		rec := httptest.NewRecorder()
		srv.Handler.ServeHTTP(rec, request)
		if allow := rec.Header().Get("Allow"); rec.Code != 405 || allow != strings.Join(expected, ", ") {
			t.Errorf("%s status %d Allow %q, want 405 and %v", path, rec.Code, allow, expected)
		}
	}
	t.Logf("verified %d released methods including both probes", count)
}
