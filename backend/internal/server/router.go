// Package server adapts core errors and module routes to HTTP.
package server

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

// Pinger is the sole dependency of the readiness probe.
type Pinger interface {
	Ping(context.Context) error
}

// Result is serialized only after a handler returns successfully. A handler
// cannot commit partial JSON before failing or panicking.
type Result struct {
	Status int
	Header http.Header
	Body   any
}

// Endpoint returns core errors directly. Path variables use Request.PathValue.
type Endpoint func(*http.Request) (Result, error)

// Routes groups methods by pattern so that 404 and 405 use our JSON envelope.
type Routes struct {
	mux     *http.ServeMux
	methods map[string]map[string]Endpoint
}

// Handle registers an endpoint at startup. GET includes HEAD.
func (r *Routes) Handle(method, pattern string, endpoint Endpoint) {
	if r.methods[pattern] == nil {
		r.methods[pattern] = make(map[string]Endpoint)
		r.mux.HandleFunc(pattern, dispatch(r.methods[pattern]))
	}
	if _, exists := r.methods[pattern][method]; exists || endpoint == nil {
		panic("invalid or duplicate endpoint")
	}
	r.methods[pattern][method] = endpoint
}

func dispatch(methods map[string]Endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		endpoint := methods[req.Method]
		if endpoint == nil && req.Method == http.MethodHead {
			endpoint = methods[http.MethodGet]
		}
		if endpoint == nil {
			var allow []string
			for method := range methods {
				allow = append(allow, method)
			}
			if methods[http.MethodGet] != nil && methods[http.MethodHead] == nil {
				allow = append(allow, http.MethodHead)
			}
			slices.Sort(allow)
			w.Header().Set("Allow", strings.Join(allow, ", "))
			writeError(w, req, errMethod)
			return
		}
		result, err := endpoint(req)
		if err != nil {
			writeError(w, req, err)
			return
		}
		writeResult(w, req, result)
	}
}

// New validates the SPA entry point and mounts modules before serving requests.
func New(addr, staticDir string, logger *slog.Logger, db Pinger, modules ...func(*Routes)) (*http.Server, error) {
	if err := checkIndex(staticDir); err != nil {
		return nil, err
	}
	routes := &Routes{mux: http.NewServeMux(), methods: make(map[string]map[string]Endpoint)}
	routes.Handle(http.MethodGet, "/api/v1/healthz", healthy)
	routes.Handle(http.MethodGet, "/api/v1/readyz", readiness(db))
	for _, register := range modules {
		register(routes)
	}
	routes.mux.HandleFunc("/", staticFiles(staticDir))
	return &http.Server{
		Addr:              addr,
		Handler:           serve(logger, routes.mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
		ErrorLog:          log.New(transportLog{logger}, "", 0),
	}, nil
}

// Protocol errors may contain raw bytes from a client, before a request exists.
type transportLog struct{ logger *slog.Logger }

func (l transportLog) Write(p []byte) (int, error) {
	l.logger.Error("HTTP transport error")
	return len(p), nil
}

func healthy(*http.Request) (Result, error) {
	return Result{Body: map[string]string{"status": "ok"}}, nil
}

func readiness(db Pinger) Endpoint {
	return func(req *http.Request) (Result, error) {
		ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			diagnostic.Failure(Logger(req), "ping database", err)
			return Result{}, errUnavailable
		}
		return healthy(req)
	}
}
