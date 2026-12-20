//go:build integration

package fetch

import (
	"context"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

// ExampleSource uses the real URL policy, response limits and TLS client.
// Only DNS and the socket destination are simulated. The address is a test
// value for example.com, never a dial destination.
func ExampleSource(t testing.TB, h http.Handler) func(context.Context, string) ([]byte, string, error) {
	t.Helper()
	server := httptest.NewTLSServer(h)
	t.Cleanup(server.Close)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	ip := netip.MustParseAddr("93.184.216.34")
	c := client{
		roots: roots,
		lookup: func(_ context.Context, network, host string) ([]netip.Addr, error) {
			if network != "ip" || host != "example.com." {
				return nil, errors.New("unexpected lookup")
			}
			return []netip.Addr{ip}, nil
		},
		dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			if network != "tcp" || address != net.JoinHostPort(ip.String(), "443") {
				return nil, errors.New("unexpected destination")
			}
			return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
		},
	}
	return c.get
}
