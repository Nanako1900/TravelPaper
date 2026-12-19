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
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

const (
	requestIDHeader = "X-Request-ID"
	maxBody         = 1 << 20
)

type loggerKey struct{}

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
	status int
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *statusWriter) WriteHeader(status int) {
	if w.status == 0 && status >= 200 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}

func serve(logger *slog.Logger, next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		var id [16]byte
		rand.Read(id[:])
		requestID := hex.EncodeToString(id[:])
		w.Header().Set(requestIDHeader, requestID)
		log := logger.With("request_id", requestID)
		r = r.WithContext(context.WithValue(r.Context(), loggerKey{}, log))
		sw := &statusWriter{ResponseWriter: w}

		defer func() {
			if value := recover(); value != nil {
				// net/http only treats the exact panic sentinel as an abort.
				if value == any(http.ErrAbortHandler) {
					panic(value)
				}
				// The panic value may contain private request data.
				log.Error("handler panic", "panic_type", fmt.Sprintf("%T", value), "stack", string(debug.Stack()))
				if sw.status == 0 {
					writeError(sw, r, &core.Error{Code: core.Internal})
				}
			}
			// Only log registered patterns, never query strings or path values.
			log.Info("access", "method", safeMethod(r.Method), "route", r.Pattern,
				"status", sw.status, "duration_ms", time.Since(start).Milliseconds())
		}()

		if err := limitBody(sw, r); err != nil {
			writeError(sw, r, err)
			return
		}
		next.ServeHTTP(sw, r)
	}
}

func safeMethod(method string) string {
	switch method {
	case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS":
		return method
	}
	return "OTHER"
}

func limitBody(w http.ResponseWriter, r *http.Request) error {
	if r.ContentLength > maxBody {
		return errTooLarge
	}
	if r.Body == nil || r.Body == http.NoBody {
		return nil
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if r.ContentLength >= 0 {
		return nil
	}
	// With chunked input even a handler that ignores its body must reject
	// oversized requests. Buffer only within the JSON API limit.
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
