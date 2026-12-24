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

// Limits overrides the 1 MiB request body, 15s read and 30s write timeouts
// for one method on one path. Zero keeps each default. A negative WriteTimeout
// clears the deadline for long-lived streams. StreamBody defers reading an
// unknown-length body to an authenticated handler. Such handlers must consume
// the bounded stream through EOF before committing any business change.
type Limits struct {
	MaxBody      int64
	StreamBody   bool
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
}

type route struct {
	handler http.Handler
	limits  Limits
}

type methodTable map[string]route

// Routes groups methods by pattern so that 404 and 405 use our JSON envelope.
type Routes struct {
	mux     *http.ServeMux
	methods map[string]methodTable
	guards  []func(*http.Request, string) error
}

// BeforeBody applies credential restrictions to every route (even unknown
// and public routes) before body processing or ServeMux redirects.
func (r *Routes) BeforeBody(guard func(*http.Request, string) error) {
	r.guards = append(r.guards, guard)
}

// HasPattern checks a literal route template, never a concrete request URL.
func (r *Routes) HasPattern(path string) bool { return r.methods[path] != nil }

// Handle registers an endpoint at startup. GET includes HEAD.
func (r *Routes) Handle(method, pattern string, endpoint Endpoint) {
	r.HandleWithLimits(method, pattern, endpoint, Limits{})
}

// HandleWithLimits registers a JSON endpoint with method-specific limits.
func (r *Routes) HandleWithLimits(method, pattern string, endpoint Endpoint, limits Limits) {
	if endpoint == nil {
		panic("nil endpoint")
	}
	r.HandleRaw(method, pattern, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		result, err := endpoint(req)
		if err != nil {
			WriteError(w, req, err)
			return
		}
		writeResult(w, req, result)
	}), limits)
}

// HandleRaw registers a file or streaming handler. It can use ResponseController
// and call WriteError before committing its response.
func (r *Routes) HandleRaw(method, pattern string, handler http.Handler, limits Limits) {
	if _, exists := r.methods[pattern][method]; exists || handler == nil || limits.MaxBody < 0 || limits.ReadTimeout < 0 {
		panic("invalid or duplicate route")
	}
	if r.methods[pattern] == nil {
		r.methods[pattern] = make(methodTable)
		r.mux.Handle(pattern, r.methods[pattern])
	}
	r.methods[pattern][method] = route{handler: handler, limits: limits}
}

func (m methodTable) lookup(method string) route {
	if method == http.MethodHead && m[method].handler == nil {
		return m[http.MethodGet]
	}
	return m[method]
}

func (m methodTable) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if h := m.lookup(req.Method).handler; h != nil {
		h.ServeHTTP(w, req)
		return
	}
	var allow []string
	for method := range m {
		allow = append(allow, method)
	}
	if m[http.MethodGet].handler != nil && m[http.MethodHead].handler == nil {
		allow = append(allow, http.MethodHead)
	}
	slices.Sort(allow)
	w.Header().Set("Allow", strings.Join(allow, ", "))
	WriteError(w, req, errMethod)
}

// New validates the SPA entry point and mounts modules before serving requests.
func New(addr, staticDir string, logger *slog.Logger, db Pinger, modules ...func(*Routes)) (*http.Server, error) {
	if err := checkIndex(staticDir); err != nil {
		return nil, err
	}
	routes := &Routes{mux: http.NewServeMux(), methods: make(map[string]methodTable)}
	routes.Handle(http.MethodGet, "/api/v1/version", siteVersion)
	routes.Handle(http.MethodGet, "/api/v1/healthz", healthy)
	routes.Handle(http.MethodGet, "/api/v1/readyz", readiness(db))
	for _, register := range modules {
		register(routes)
	}
	routes.mux.HandleFunc("/", staticFiles(staticDir))
	return &http.Server{
		Addr:              addr,
		Handler:           serve(logger, routes),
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
			diagnostic.Failure(Logger(req), "ping database", diagnostic.At("server", "ping database", err))
			return Result{}, ErrUnavailable
		}
		return healthy(req)
	}
}
