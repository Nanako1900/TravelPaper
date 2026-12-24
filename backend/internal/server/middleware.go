package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

const (
	requestIDHeader = "X-Request-ID"
	maxBody         = 1 << 20
)

type loggerKey struct{}

type cookieKey struct{}

// SetCookie lets the authentication adapter renew a cookie even when the
// following command returns a domain error. Never expose the response writer.
func SetCookie(r *http.Request, c *http.Cookie) {
	if header, ok := r.Context().Value(cookieKey{}).(http.Header); ok {
		header.Add("Set-Cookie", c.String())
	}
}

// Logger returns the request-scoped logger for a registered endpoint.
func Logger(r *http.Request) *slog.Logger {
	logger, ok := r.Context().Value(loggerKey{}).(*slog.Logger)
	if !ok {
		return slog.Default()
	}
	return logger
}

type statusWriter struct {
	http.ResponseWriter
	requestID string
	status    int
	shared    bool
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *statusWriter) WriteHeader(status int) {
	if w.status == 0 {
		// A raw handler may have replaced or cleared the headers.
		header := w.Header()
		for key := range header {
			if strings.EqualFold(key, requestIDHeader) {
				delete(header, key)
			}
		}
		header.Set(requestIDHeader, w.requestID)
		// Enforce the policy at commit time, including failed methods,
		// pre-handler errors, SPA fallbacks and raw photo responses.
		if w.shared {
			header.Set("X-Robots-Tag", "noindex")
			header.Set("Cache-Control", "no-store")
			header.Set("Referrer-Policy", "no-referrer")
		}
		if status >= 200 || status == http.StatusSwitchingProtocols {
			w.status = status
		}
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}

// A flush without a Write still commits a 200, including on an empty stream.
func (w *statusWriter) FlushError() error {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return http.NewResponseController(w.ResponseWriter).Flush()
}

func (w *statusWriter) Flush() { _ = w.FlushError() }

// Resolve policy before reading the body. ServeMux.ServeHTTP below still
// performs dispatch so handlers get PathValue. Only our method tables carry
// trusted patterns. A redirect or a nested handler can expose a concrete path.
func policy(mux *http.ServeMux, req *http.Request) (string, Limits) {
	h, pattern := mux.Handler(req)
	if m, ok := h.(methodTable); ok {
		return pattern, m.lookup(req.Method).limits
	}
	name := strings.TrimPrefix(req.URL.Path, "/")
	if reserved(name) {
		first, _, _ := strings.Cut(name, "/")
		return "/" + first + "/{...}", Limits{}
	}
	return "/", Limits{}
}

func serve(logger *slog.Logger, routes *Routes) http.HandlerFunc {
	mux := routes.mux
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		var id [16]byte
		rand.Read(id[:])
		requestID := hex.EncodeToString(id[:])
		w.Header().Set(requestIDHeader, requestID)
		pattern, limits := policy(mux, r)
		if strings.HasPrefix(pattern, "/api/v1/me/feedback") || strings.HasPrefix(pattern, "/api/v1/owner/feedback") || strings.HasPrefix(pattern, "/api/v1/feedback-queue") || pattern == "/api/v1/version" {
			w.Header().Set("Cache-Control", "private, no-store")
		}
		log := logger.With("request_id", requestID, "route", pattern)
		r = r.WithContext(context.WithValue(r.Context(), loggerKey{}, log))
		r = r.WithContext(context.WithValue(r.Context(), cookieKey{}, w.Header()))
		shared := strings.HasPrefix(r.URL.Path, "/s/") || strings.HasPrefix(r.URL.Path, "/api/v1/public/")
		sw := &statusWriter{ResponseWriter: w, requestID: requestID, shared: shared}

		defer func() {
			abort := false
			if value := recover(); value != nil {
				// net/http only treats the exact panic sentinel as an abort.
				if value == any(http.ErrAbortHandler) {
					panic(value)
				}
				// The panic value may contain private request data.
				log.Error("handler panic", "panic_type", fmt.Sprintf("%T", value), "stack", string(debug.Stack()))
				if sw.status == 0 {
					clear(sw.Header())
					WriteError(sw, r, diagnostic.At("server", "recover handler panic", &core.Error{Code: core.Internal}))
				} else {
					// A partial file must not appear to have completed normally.
					abort = true
				}
			}
			if sw.status == 0 {
				sw.WriteHeader(http.StatusOK)
			}
			log.Info("access", "method", safeMethod(r.Method),
				"status", sw.status, "duration_ms", time.Since(start).Milliseconds())
			if abort {
				panic(http.ErrAbortHandler)
			}
		}()

		for _, guard := range routes.guards {
			if err := guard(r, pattern); err != nil {
				WriteError(sw, r, err)
				return
			}
		}
		if err := limits.apply(sw, r); err != nil {
			WriteError(sw, r, err)
			return
		}
		mux.ServeHTTP(sw, r)
	}
}

func safeMethod(method string) string {
	switch method {
	case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS":
		return method
	}
	return "OTHER"
}

func (l Limits) apply(w http.ResponseWriter, r *http.Request) error {
	if l.ReadTimeout > 0 {
		err := http.NewResponseController(w).SetReadDeadline(time.Now().Add(l.ReadTimeout))
		if err != nil && !errors.Is(err, http.ErrNotSupported) {
			return diagnostic.At("server", "set read deadline", err)
		}
	}
	if l.WriteTimeout != 0 {
		var deadline time.Time
		if l.WriteTimeout > 0 {
			deadline = time.Now().Add(l.WriteTimeout)
		}
		// net/http resets deadlines between requests. Writers without a
		// transport (e.g. httptest.ResponseRecorder) may not support them.
		err := http.NewResponseController(w).SetWriteDeadline(deadline)
		if err != nil && !errors.Is(err, http.ErrNotSupported) {
			return diagnostic.At("server", "set write deadline", err)
		}
	}
	if l.MaxBody == 0 {
		l.MaxBody = maxBody
	}
	return limitBody(w, r, l.MaxBody, l.StreamBody)
}

func limitBody(w http.ResponseWriter, r *http.Request, limit int64, stream bool) error {
	if r.ContentLength > limit {
		return errTooLarge
	}
	if r.Body == nil || r.Body == http.NoBody {
		return nil
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if r.ContentLength > 0 || stream {
		return nil
	}
	// Reject oversized chunked bodies before any handler can write or
	// ignore them. Known-length uploads above stay streaming.
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var large *http.MaxBytesError
		if errors.As(err, &large) {
			return errTooLarge
		}
		return &core.Error{Code: core.InvalidRequest, Fields: []string{"body"}}
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	return nil
}
