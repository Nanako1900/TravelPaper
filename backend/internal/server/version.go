package server

import (
	"net/http"
	"regexp"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Set by the image builder, never by the runtime environment.
var buildCommit string
var revision = regexp.MustCompile(`^[0-9a-f]{12}([0-9a-f]{28})?$`)

func siteVersion(r *http.Request) (Result, error) {
	if r.URL.RawQuery != "" || r.ContentLength != 0 || len(r.Header.Values("X-Change-Set"))+len(r.Header.Values("If-Match"))+len(r.Header.Values("Idempotency-Key")) != 0 {
		return Result{}, core.Invalid("request")
	}
	commit := "unknown"
	if revision.MatchString(buildCommit) {
		commit = buildCommit[:12]
	}
	return Result{Body: map[string]string{"commit": commit}}, nil
}
