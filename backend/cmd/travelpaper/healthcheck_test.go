package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProbeAddressIsLocalAndUsesTheConfiguredPort(t *testing.T) {
	for _, tc := range []struct{ addr, target string }{
		{"", "127.0.0.1:8080"}, {":8123", "127.0.0.1:8123"}, {"0.0.0.0:8123", "127.0.0.1:8123"}, {"127.0.0.2:8090", "127.0.0.2:8090"},
		{"localhost:8080", "127.0.0.1:8080"}, {"[::]:9000", "[::1]:9000"}, {"[::1]:9123", "[::1]:9123"}, {"[::ffff:127.0.0.1]:1234", "127.0.0.1:1234"},
	} {
		if got, ok := localProbe(tc.addr); !ok || got != "http://"+tc.target+"/api/v1/readyz" {
			t.Errorf("%q -> %q, want readiness on %s", tc.addr, got, tc.target)
		}
	}
	for _, addr := range []string{"localhost", "localhost:0", "localhost:65536", "127.0.0.1:http", "example.org:8080", "192.0.2.1:8080", "[::1%abc]:80", "[2001:db8::1]:80", "[::ffff:192.0.2.1]:8080"} {
		if _, ok := localProbe(addr); ok {
			t.Errorf("unexpected target %s", addr)
		}
	}
}

func TestImageHealthcheckRequiresDirectReadinessAndNeverReadsCredentials(t *testing.T) {
	const ready = `{"status":"ok"}`
	for _, tc := range []struct {
		name   string
		status int
		body   string
		code   int
	}{
		{"ready", 200, ready, 0}, {"database offline", 503, ready, 1}, {"wrong probe", 200, `{"status":"failed"}`, 1},
		{"SPA", 200, "<html>sample</html>", 1}, {"redirect", 302, "", 1}, {"trailing", 200, ready + strings.Repeat(" ", 80) + "sample", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.RequestURI != "/api/v1/readyz" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
					t.Error("wrong probe request")
				}
				if tc.status == 302 {
					http.Redirect(w, r, "/api/v1/healthz", http.StatusFound)
					return
				}
				w.WriteHeader(tc.status)
				if _, err := w.Write([]byte(tc.body)); err != nil {
					t.Error(err)
				}
			}))
			t.Cleanup(s.Close)
			get := func(k string) string {
				if k != "LISTEN_ADDR" {
					t.Fatalf("unexpected setting %s", k)
				}
				return s.Listener.Addr().String()
			}
			var log bytes.Buffer
			runProbe := func(ctx context.Context) int { return run(ctx, []string{"healthcheck"}, get, &log) }
			if code := runProbe(t.Context()); code != tc.code || log.Len() != 0 {
				t.Fatalf("healthcheck exit=%d, expected %d without output", code, tc.code)
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if runProbe(ctx) != 1 {
				t.Fatal("cancelled probe reported ready")
			}
			s.Close()
			if runProbe(t.Context()) != 1 {
				t.Fatal("closed listener reported ready")
			}
		})
	}
	if healthcheck(t.Context(), "invalid") != 1 {
		t.Fatal("invalid address reported ready")
	}
}
