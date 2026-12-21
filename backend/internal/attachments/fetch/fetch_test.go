package fetch

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Only dial this test's loopback listener and trust its httptest certificate.
func localClient(t *testing.T, handler http.HandlerFunc) client {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	t.Cleanup(server.Close)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	return client{
		roots: roots,
		lookup: func(context.Context, string, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr(exampleV4)}, nil
		},
		dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
		},
	}
}

func TestPinnedTLSRequest(t *testing.T) {
	const payload = "example\x00\xff"
	c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Host != "example.com:443" || r.TLS.ServerName != "example.com" ||
			r.RequestURI != "/photos/example.png?q=a%2Fb" || r.Header.Get("Accept-Encoding") != "identity" {
			t.Error("request did not preserve the original HTTPS target")
		}
		for _, key := range []string{"Cookie", "Authorization", "Proxy-Authorization", "Referer"} {
			if len(r.Header.Values(key)) != 0 {
				t.Errorf("unexpected request header %s", key)
			}
		}
		w.Header().Set("Content-Type", "Image/PNG; name=example")
		_, _ = io.WriteString(w, payload)
	})
	var lookups, dials atomic.Int32
	c.lookup = func(_ context.Context, network, host string) ([]netip.Addr, error) {
		if lookups.Add(1) != 1 || network != "ip" || host != "example.com." {
			t.Error("expected one absolute dual-stack lookup")
		}
		return []netip.Addr{netip.MustParseAddr(exampleV6), netip.MustParseAddr(exampleV4)}, nil
	}
	localDial := c.dial
	c.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		requireDeadline(ctx, t, 5*time.Second)
		if dials.Add(1) == 1 {
			if network != "tcp" || address != "["+exampleV6+"]:443" {
				t.Error("expected first validated IP")
			}
			return nil, errors.New("example dial error")
		}
		if network != "tcp" || address != exampleV4+":443" {
			t.Error("expected second validated IP")
		}
		return localDial(ctx, network, address)
	}
	data, media, err := c.get(t.Context(), "https://example.com:443/photos/example.png?q=a%2Fb")
	if err != nil || string(data) != payload || media != "image/png" || lookups.Load() != 1 || dials.Load() != 2 {
		t.Fatalf("expected original bytes after the second dial, got %d bytes and %T", len(data), err)
	}
}

func TestFetchIdentifiesTravelPaperToImageSource(t *testing.T) {
	const want = "TravelPaper/1.0.0 (https://github.com/Nanako1900/TravelPaper)"
	c := localClient(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Values("User-Agent"); len(got) != 1 || got[0] != want {
			t.Errorf("source received User-Agent %q, want only %q", got, want)
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = io.WriteString(w, "example")
	})
	data, media, err := c.get(t.Context(), exampleURL+"?ref=example")
	if err != nil || media != "image/png" || string(data) != "example" {
		t.Fatalf("identified fetch = %d bytes, %q, %v", len(data), media, err)
	}
}

func TestTLSRejectsWrongHost(t *testing.T) {
	c := localClient(t, func(http.ResponseWriter, *http.Request) { t.Error("unexpected HTTP request") })
	requireInvalid(t, c, "https://example.org/photos/example.png")
}

func TestSingleResponseOnly(t *testing.T) {
	for name, status := range map[string]int{
		"redirect": http.StatusFound, "partial": http.StatusPartialContent,
		"remote error": http.StatusBadGateway, "oversized headers": http.StatusOK,
	} {
		t.Run(name, func(t *testing.T) {
			var requests atomic.Int32
			c := localClient(t, func(w http.ResponseWriter, _ *http.Request) {
				requests.Add(1)
				w.Header().Set("Content-Type", "image/png")
				if status == http.StatusOK {
					w.Header().Set("X-Example", strings.Repeat("a", 64<<10))
				}
				if status == http.StatusFound {
					w.Header().Set("Location", "/another.png")
				}
				w.WriteHeader(status)
				_, _ = io.WriteString(w, "example")
			})
			requireInvalid(t, c, exampleURL)
			if requests.Load() != 1 {
				t.Error("expected exactly one request")
			}
		})
	}
}

func TestTransportIsolation(t *testing.T) {
	c := offline(t)
	tr := c.transport(t.Context(), "example.com", []netip.Addr{netip.MustParseAddr(exampleV4)})
	if tr.Proxy != nil || !tr.DisableKeepAlives || !tr.DisableCompression ||
		tr.TLSHandshakeTimeout != 5*time.Second || tr.ResponseHeaderTimeout != 5*time.Second {
		t.Error("expected isolated transport with bounded TLS and response header times")
	}
	for _, address := range []string{"example.com:8443", "example.org:443"} {
		conn, err := tr.DialContext(t.Context(), "tcp", address)
		if conn != nil || !reflect.DeepEqual(err, core.Invalid("source_url")) {
			t.Error("unexpected dial target accepted")
		}
	}
}

func TestDialBoundAndCancellation(t *testing.T) {
	for _, stop := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		ips := make([]netip.Addr, 5)
		for i := range ips {
			ips[i] = netip.MustParseAddr(exampleV4)
		}
		calls, want := 0, 4
		c := client{dial: func(context.Context, string, string) (net.Conn, error) {
			calls++
			if stop {
				cancel()
				want = 1
			}
			return nil, errors.New("example dial error")
		}}
		tr := c.transport(ctx, "example.com", ips)
		conn, err := tr.DialContext(t.Context(), "tcp", "example.com:443")
		cancel()
		if calls != want || conn != nil || !reflect.DeepEqual(err, core.Invalid("source_url")) {
			t.Errorf("expected sanitized failure after %d attempts, got %d and %T", want, calls, err)
		}
	}
}

func TestGetRejectsMissingSource(t *testing.T) {
	data, media, err := Get(t.Context(), "")
	if data != nil || media != "" || !reflect.DeepEqual(err, core.Invalid("source_url")) {
		t.Error("expected invalid source_url")
	}
}

func TestCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	data, media, err := offline(t).get(ctx, exampleURL)
	if data != nil || media != "" || !reflect.DeepEqual(err, core.Invalid("source_url")) {
		t.Error("expected cancellation before lookup")
	}
	ctx, cancel = context.WithCancel(t.Context())
	defer cancel()
	c := localClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = io.WriteString(w, "example")
		_ = http.NewResponseController(w).Flush()
		cancel()
	})
	data, media, err = c.get(ctx, exampleURL)
	if data != nil || media != "" || !reflect.DeepEqual(err, core.Invalid("source_url")) {
		t.Error("returned partial response after cancellation")
	}
}
