package web

import (
	"bytes"
	"crypto/hmac"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/feedback"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

const (
	mine       = "/api/v1/me/feedback"
	ownerInbox = "/api/v1/owner/feedback"
)

// Bound resident image buffers before reading uploads or loading bytea.
// Decoders also share the process-wide image budget with book attachments.
var submissionSlots = make(chan struct{}, 3)
var screenshotSlots = make(chan struct{}, 2)

func (a API) feedbackRoutes(r *server.Routes) {
	for _, path := range []string{mine, ownerInbox} {
		for _, route := range []struct{ method, path string }{
			{"GET", path}, {"GET", path + "/{id}"}, {"DELETE", path + "/{id}"},
		} {
			r.Handle(route.method, route.path, a.inbox(route.path, r))
		}
	}
	r.HandleWithLimits("POST", mine, a.inbox(mine, r), server.Limits{MaxBody: feedback.ImageLimit + (64 << 10), StreamBody: true, ReadTimeout: 2 * time.Minute, WriteTimeout: 4 * time.Minute})
	for _, path := range []string{mine + "/seen", mine + "/{id}/replies", mine + "/{id}/resolve"} {
		r.Handle("POST", path, a.inbox(path, r))
	}
	r.Handle("PATCH", ownerInbox+"/{id}", a.inbox(ownerInbox+"/{id}", r))
	r.HandleRaw("GET", ownerInbox+"/{id}/screenshot", http.HandlerFunc(a.screenshot), server.Limits{})
}

// Browser owners must be checked before write CSRF to avoid disclosing
// whether an endpoint exists to unauthorized users.
func (a API) owner(r *http.Request) (feedback.Scope, error) {
	denied := &core.Error{Code: core.NotFound}
	if len(a.owners) == 0 || len(r.Header.Values("Authorization")) != 0 {
		return feedback.Scope{}, denied
	}
	p, err := a.Resolve(r)
	if err != nil {
		if domain, ok := errors.AsType[*core.Error](err); ok && domain.Code == core.Unauthenticated {
			return feedback.Scope{}, denied
		}
		return feedback.Scope{}, err
	}
	if p.Actor.Via != core.Web || p.AppSessionID != "" || !a.owners[p.Actor.UserID] {
		return feedback.Scope{}, denied
	}
	renewSession(r)
	if r.Method != "GET" && r.Method != "HEAD" {
		values := r.Header.Values("X-TP-CSRF")
		if len(values) != 1 || p.CSRF == "" || !hmac.Equal([]byte(values[0]), []byte(p.CSRF)) {
			return feedback.Scope{}, &core.Error{Code: core.Forbidden}
		}
	}
	return feedback.Scope{User: p.Actor.UserID, Owner: true}, nil
}

func (a API) feedbackScope(r *http.Request, path string) (feedback.Scope, error) {
	if strings.HasPrefix(path, ownerInbox) {
		return a.owner(r)
	}
	p, err := a.principal(r)
	if err != nil {
		return feedback.Scope{}, err
	}
	if p.Actor.Via != core.Web {
		return feedback.Scope{}, &core.Error{Code: core.HumanOnly}
	}
	return feedback.Scope{User: p.Actor.UserID}, nil
}

func feedbackHeaders(r *http.Request, list, submit bool) error {
	if len(r.Header.Values("X-Change-Set")) > 0 {
		return core.Invalid("X-Change-Set")
	}
	keys := r.Header.Values("Idempotency-Key")
	if submit && len(keys) != 1 || !submit && len(keys) > 0 {
		return core.Invalid("Idempotency-Key")
	}
	if len(r.Header.Values("Content-Type")) > 1 {
		return core.Invalid("Content-Type")
	}
	if r.URL.RawQuery != "" {
		query, err := url.ParseQuery(r.URL.RawQuery)
		if !list || err != nil {
			return core.Invalid("query")
		}
		for k := range query {
			if k != "cursor" && k != "limit" {
				return core.Invalid("query")
			}
		}
	}
	if r.PathValue("id") != "" && !core.ValidID(r.PathValue("id")) {
		return &core.Error{Code: core.NotFound}
	}
	if r.Method != "PATCH" && r.Method != "POST" && r.ContentLength != 0 {
		if n, err := io.Copy(io.Discard, r.Body); err != nil || n != 0 {
			return core.Invalid("body")
		}
	}
	return nil
}

func (a API) inbox(path string, routes *server.Routes) server.Endpoint {
	return func(r *http.Request) (server.Result, error) {
		scope, err := a.feedbackScope(r, path)
		if err != nil {
			return server.Result{}, err
		}
		submit := path == mine && r.Method == "POST"
		list := (path == mine || path == ownerInbox) && (r.Method == "GET" || r.Method == "HEAD")
		if err = feedbackHeaders(r, list, submit); err != nil {
			return server.Result{}, err
		}
		if r.Method == "PATCH" || strings.HasSuffix(path, "/resolve") || strings.HasSuffix(path, "/replies") {
			return a.feedbackChange(r, scope, strings.HasSuffix(path, "/resolve"))
		}
		if _, err = parseVersion(r.Header.Values("If-Match"), noMatch); err != nil {
			return server.Result{}, err
		}
		ctx, id := r.Context(), r.PathValue("id")
		switch {
		case list:
			cursor, limit, pageErr := paging(r)
			if pageErr != nil {
				return server.Result{}, pageErr
			}
			data, readErr := a.Feedback.List(ctx, scope, cursor, limit)
			return server.Result{Body: data}, readErr
		case submit:
			select {
			case submissionSlots <- struct{}{}:
				defer func() { <-submissionSlots }()
			case <-ctx.Done():
				return server.Result{}, ctx.Err()
			}
			in := feedback.Submission{User: scope.User, Key: r.Header.Get("Idempotency-Key"), Platform: "web", HasPattern: routes.HasPattern}
			if len(r.Header.Values("Authorization")) != 0 {
				in.Platform = "ios"
			}
			if err = readMultipart(r, feedbackPart(&in)); err != nil {
				return server.Result{}, err
			}
			data, writeErr := a.Feedback.Submit(ctx, in)
			return server.Result{Body: data, Status: 201}, writeErr
		case path == mine+"/seen":
			return a.markSeen(r, scope.User)
		case r.Method == "DELETE":
			return server.Result{Status: 204}, a.Feedback.Delete(ctx, scope, id)
		default:
			data, readErr := a.Feedback.Detail(ctx, scope, id)
			return server.Result{Body: data}, readErr
		}
	}
}

func (a API) markSeen(r *http.Request, user string) (server.Result, error) {
	d, err := readObject(r, requiredObject)
	if err != nil {
		return server.Result{}, err
	}
	version, ok := core.Int64(d["version"])
	if !fields.Exact(d, "id", "version") || !core.ValidID(d.String("id")) || !ok || version < 1 {
		return server.Result{}, core.Invalid("body")
	}
	return server.Result{Status: 204}, a.Feedback.Seen(r.Context(), user, d.String("id"), version)
}

func (a API) feedbackChange(r *http.Request, scope feedback.Scope, resolve bool) (server.Result, error) {
	v, err := parseVersion(r.Header.Values("If-Match"), matchRequired)
	if err != nil {
		return server.Result{}, err
	}
	d, err := readObject(r, requiredObject)
	if err != nil {
		return server.Result{}, err
	}
	out, err := a.Feedback.Change(r.Context(), scope, r.PathValue("id"), *v, d, resolve)
	return server.Result{Body: out}, err
}

func (a API) screenshot(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, err := a.owner(r)
	if err == nil {
		err = feedbackHeaders(r, false, false)
	}
	if err == nil {
		_, err = parseVersion(r.Header.Values("If-Match"), noMatch)
	}
	if err != nil {
		server.WriteError(w, r, err)
		return
	}
	select {
	case screenshotSlots <- struct{}{}:
		defer func() { <-screenshotSlots }()
	case <-r.Context().Done():
		return
	}
	mimeType, content, err := a.Feedback.Screenshot(r.Context(), r.PathValue("id"))
	if err != nil {
		server.WriteError(w, r, err)
		return
	}
	switch mimeType {
	case "image/jpeg":
		w.Header().Set("Content-Type", "image/jpeg")
	case "image/png":
		w.Header().Set("Content-Type", "image/png")
	default:
		server.WriteError(w, r, &core.Error{Code: core.Internal})
		return
	}
	if _, err = io.Copy(w, bytes.NewReader(content)); err != nil {
		panic(http.ErrAbortHandler)
	}
}

func feedbackPart(in *feedback.Submission) func(*multipart.Part, map[string]bool) error {
	return func(p *multipart.Part, seen map[string]bool) error {
		name := p.FormName()
		typ, _, err := mime.ParseMediaType(p.Header.Get("Content-Type"))
		if err != nil || len(p.Header.Values("Content-Disposition")) != 1 || len(p.Header.Values("Content-Type")) != 1 ||
			len(p.Header.Values("Content-Transfer-Encoding")) != 0 || seen[name] || name != "payload" && name != "screenshot" {
			return core.Invalid("body")
		}
		seen[name] = true
		limit := int64(64 << 10)
		if name == "screenshot" {
			limit = feedback.ImageLimit
		}
		data, err := io.ReadAll(io.LimitReader(p, limit+1))
		if err != nil {
			return uploadError(err)
		}
		if int64(len(data)) > limit {
			return core.ErrTooLarge
		}
		if name == "screenshot" {
			if len(data) == 0 || p.FileName() == "" {
				return core.Invalid("screenshot")
			}
			in.MIME, in.Screenshot = typ, data
			return nil
		}
		if typ != "application/json" {
			return core.Invalid("payload")
		}
		in.Payload, err = fields.DecodeObject(data)
		return err
	}
}
