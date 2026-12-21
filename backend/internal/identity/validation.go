package identity

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func validCallback(query url.Values) bool {
	if query.Has("code") {
		return len(query) == 2 && len(query["code"]) == 1 && opaque(query.Get("code"), 4096)
	}
	for k, v := range query {
		if len(v) != 1 || k != "state" && k != "error" && k != "error_description" && k != "error_uri" {
			return false
		}
	}
	return text(query.Get("error"), 128) &&
		(!query.Has("error_description") || text(query.Get("error_description"), 2048)) &&
		(!query.Has("error_uri") || httpURL(query.Get("error_uri")))
}

func text(s string, limit int) bool {
	return fields.Text(s, limit) && !strings.ContainsFunc(s, unicode.IsControl)
}

func opaque(s string, limit int) bool {
	return text(s, limit) && strings.IndexFunc(s, unicode.IsSpace) == -1
}

func httpURL(raw string) bool {
	return fields.URL(raw) && !strings.ContainsFunc(raw, unicode.IsControl)
}

var percentEscape = regexp.MustCompile("%[[:xdigit:]]{2}")

// Check all layers of escaping, including query and fragment, without
// rewriting the path used for the eventual redirect. Reject deep nesting.
func localPath(raw string) bool {
	for depth := range 5 {
		if !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") ||
			strings.Contains(raw, "\\") || !opaque(raw, 2048) {
			return false
		}
		if !strings.Contains(raw, "%") || depth > 0 && !percentEscape.MatchString(raw) {
			return true
		}
		next, err := url.PathUnescape(raw)
		if err != nil {
			return false
		}
		raw = next
	}
	return false
}
