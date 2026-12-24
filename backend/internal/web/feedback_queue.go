package web

import (
	"crypto/hmac"
	"encoding/base64"
	"net/http"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/feedback"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

const queuePath = "/api/v1/feedback-queue"

func (a API) queueRoutes(r *server.Routes) {
	r.BeforeBody(a.queueCredentials)
	r.Handle("GET", queuePath, a.queue)
	r.Handle("GET", queuePath+"/status", a.queue)
	r.Handle("PATCH", queuePath+"/{id}", a.queue)
}

// No fallback to sessions, AI, static files, HEAD, or public endpoints. This
// runs before reading any request body. The pattern is the mux's trusted
// template, never a client-supplied prefix or query parameter.
func (a API) queueCredentials(r *http.Request, pattern string) error {
	if r.Method == "HEAD" && (pattern == queuePath || pattern == queuePath+"/status") {
		return &core.Error{Code: core.Unauthenticated}
	}
	var digest string
	switch {
	case pattern == queuePath && r.Method == "GET":
		digest = a.readDigest
	case pattern == queuePath+"/status" && r.Method == "GET",
		pattern == queuePath+"/{id}" && r.Method == "PATCH":
		digest = a.writeDigest
	default:
		for _, h := range r.Header.Values("Authorization") {
			if strings.Contains(h, "tpfb.") {
				return &core.Error{Code: core.Unauthenticated}
			}
		}
		return nil
	}
	if digest == "" {
		return &core.Error{Code: core.NotFound}
	}
	token, ok := account.Bearer(r)
	secret, prefixed := strings.CutPrefix(token, "tpfb.")
	raw, err := base64.RawURLEncoding.Strict().DecodeString(secret)
	if !ok || !prefixed || len(secret) != 43 || err != nil || len(raw) != 32 || len(r.Header.Values("Cookie")) != 0 ||
		!hmac.Equal([]byte(core.LinkDigest(token)), []byte(digest)) {
		return &core.Error{Code: core.Unauthenticated}
	}
	return nil
}

func (a API) queue(r *http.Request) (server.Result, error) {
	status := r.Pattern == queuePath+"/status"
	if err := feedbackHeaders(r, status, false); err != nil {
		return server.Result{}, err
	}
	if r.Method == "PATCH" {
		return a.feedbackChange(r, feedback.Scope{Processor: true}, false)
	}
	if _, err := parseVersion(r.Header.Values("If-Match"), noMatch); err != nil {
		return server.Result{}, err
	}
	if status {
		cursor, limit, err := paging(r)
		if err != nil {
			return server.Result{}, err
		}
		data, err := a.Feedback.States(r.Context(), cursor, limit)
		return server.Result{Body: data}, err
	}
	data, err := a.Feedback.Queue(r.Context())
	return server.Result{Body: data}, err
}
