package account

import (
	"net/http"
	"strings"
)

// Bearer accepts exactly one header. Ambiguous credentials must not fall
// through to cookie authentication or another token family.
func Bearer(r *http.Request) (string, bool) {
	headers := r.Header.Values("Authorization")
	if len(headers) != 1 || r.URL.Query().Has("access_token") {
		return "", false
	}
	typ, raw, ok := strings.Cut(headers[0], " ")
	if !ok || !strings.EqualFold(typ, "Bearer") || raw == "" || len(raw) > 512 || strings.ContainsAny(raw, " \t\r\n,") {
		return "", false
	}
	return raw, true
}
