package identity

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

func validCallback(query url.Values) bool {
	if query.Has("code") {
		return len(query) == 2 && len(query["code"]) == 1 && opaque(query.Get("code"), 4096)
	}
	if query.Get("error") != "access_denied" {
		return false
	}
	for name, values := range query {
		if len(values) != 1 {
			return false
		}
		switch name {
		case "state", "error":
		case "error_description":
			if !text(values[0], 2048) {
				return false
			}
		case "error_uri":
			if !httpURL(values[0]) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func text(s string, limit int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= limit &&
		strings.TrimSpace(s) != "" && strings.IndexFunc(s, unicode.IsControl) == -1
}

func opaque(s string, limit int) bool {
	return text(s, limit) && strings.IndexFunc(s, unicode.IsSpace) == -1
}

func httpURL(raw string) bool {
	if !opaque(raw, 2048) || strings.Contains(raw, "\\") ||
		!strings.HasPrefix(raw, "https://") && !strings.HasPrefix(raw, "http://") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil {
		return false
	}
	_, err = url.PathUnescape(u.RawQuery)
	return err == nil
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
