//go:build integration

package attachments

import (
	"net/http"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/fetch"
)

// ServeExamplePhotos routes this fixture's HTTPS downloads only to the
// local test server. Call before sending any uploads to the fixture.
func (s *Service) ServeExamplePhotos(t testing.TB, h http.HandlerFunc) {
	t.Helper()
	s.remote = fetch.ExampleSource(t, h)
}
