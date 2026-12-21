package fetch

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Addresses representing example.com are only compared as values. No test
// dials them or consults the system resolver.
const (
	exampleURL = "https://example.com/photos/example.png"
	exampleV4  = "93.184.216.34"
	exampleV6  = "2606:2800:220:1:248:1893:25c8:1946"
)

func requireFailure(t *testing.T, c client, raw string, want error) {
	t.Helper()
	data, media, err := c.get(t.Context(), raw)
	if data != nil || media != "" || !reflect.DeepEqual(err, want) {
		t.Fatalf("want only %v, got %d bytes and %T", want, len(data), err)
	}
	if problem, ok := errors.AsType[*core.Error](err); !ok || !reflect.DeepEqual(problem, core.Invalid("source_url")) {
		t.Error("lost the public source_url validation error")
	}
}

func offline(t *testing.T) client {
	return client{
		lookup: func(context.Context, string, string) ([]netip.Addr, error) {
			t.Error("unexpected lookup")
			return nil, errors.New("example lookup error")
		},
		dial: func(context.Context, string, string) (net.Conn, error) {
			t.Error("unexpected dial")
			return nil, errors.New("example dial error")
		},
	}
}

func TestInvalidSourceBeforeLookup(t *testing.T) {
	for name, raw := range map[string]string{
		"empty": "", "insecure": "http://example.com/a", "relative": "/a",
		"missing host": "https:///a", "opaque": "https:example.com",
		"user": "https://example@example.com/", "empty user": "https://@example.com/",
		"fragment": exampleURL + "#a", "empty fragment": exampleURL + "#",
		"port": "https://example.com:8443/", "empty port": "https://example.com:/",
		"padded port": "https://example.com:0443/", "space": exampleURL + " ",
		"backslash": exampleURL + "\\", "escape": exampleURL + "?n=%",
		"length": exampleURL + strings.Repeat("a", 2049-len(exampleURL)),
		"local":  "https://example.LOCAL/", "private": "https://example.internal/",
		"non-public": "https://example.localhost./", "single label": "https://example/",
		"empty label": "https://example..com/", "bad label": "https://-example.com/",
		"long label":     "https://" + strings.Repeat("a", 64) + ".com/",
		"long host":      "https://" + strings.Repeat(strings.Repeat("a", 63)+".", 4) + "com/",
		"numeric suffix": "https://example.123/", "bracketed domain": "https://[example.com]/",
		"bracketed v4": "https://[" + exampleV4 + "]/", "loopback": "https://[::1]/",
		"reserved": "https://192.0.2.1/", "zone": "https://[" + exampleV6 + "%25example]/",
	} {
		t.Run(name, func(t *testing.T) { requireFailure(t, offline(t), raw, core.Invalid("source_url")) })
	}
}

func TestPublicLiteralsWithoutDNS(t *testing.T) {
	for raw, want := range map[string]string{
		"https://" + exampleV4 + ":443/a": exampleV4,
		"https://[" + exampleV6 + "]/a":   exampleV6,
	} {
		u, ok := source(raw)
		if !ok {
			t.Fatal("valid literal rejected")
		}
		ips, err := offline(t).resolve(t.Context(), u)
		if err != nil || len(ips) != 1 || ips[0].String() != want {
			t.Fatal("literal was not pinned")
		}
	}
	if _, ok := source(exampleURL + strings.Repeat("a", 2048-len(exampleURL))); !ok {
		t.Fatal("maximum length URL rejected")
	}
}

func TestResolveRequiresIPv6BracketsOnly(t *testing.T) {
	// Exercise the resolver's own authority checks independently of url.Parse.
	for _, host := range []string{"[example.com]", "[" + exampleV4 + "]"} {
		ips, err := offline(t).resolve(t.Context(), &url.URL{Scheme: "https", Host: host})
		if !reflect.DeepEqual(err, core.Invalid("source_url")) || ips != nil {
			t.Error("accepted bracketed non-IPv6 host")
		}
	}
}

func TestSpecialAddresses(t *testing.T) {
	if public(netip.Addr{}) {
		t.Fatal("invalid address allowed")
	}
	for i, text := range []string{
		"0.0.0.0", "0.1.2.3", "10.1.2.3", "100.64.0.1", "100.127.255.255", "127.0.0.1",
		"168.63.129.16", "169.254.0.1", "172.16.0.1", "172.31.255.255", "192.0.0.9",
		"192.0.2.1", "192.31.196.1", "192.52.193.1", "192.88.99.1", "192.168.0.1",
		"192.175.48.1", "198.19.255.255", "198.51.100.1", "203.0.113.1", "224.0.0.1",
		"240.0.0.1", "255.255.255.255", "::", "::1", "::ffff:" + exampleV4, "::ffff:127.0.0.1",
		"64:ff9b::1", "64:ff9b:1::1", "100::1", "100:0:0:1::1", "2001::1", "2001:20::1",
		"2001:db8::1", "2002::1", "2620:4f:8000::1", "3ffe::1", "3fff::1",
		"5f00::1", "fc00::1", "fe80::1", "ff02::1", exampleV6 + "%example",
	} {
		if public(netip.MustParseAddr(text)) {
			t.Errorf("special address %d allowed", i)
		}
	}
}

func TestRejectEntireDNSAnswerBeforeDial(t *testing.T) {
	v4, v6 := netip.MustParseAddr(exampleV4), netip.MustParseAddr(exampleV6)
	many := make([]netip.Addr, 33)
	for i := range many {
		many[i] = v4
	}
	for name, answers := range map[string][]netip.Addr{
		"empty": nil, "too many": many, "error": {v4},
		"first": {netip.IPv6Loopback(), v4}, "last": {v4, v6, netip.MustParseAddr("192.0.2.1")},
		"beyond dial attempts": {v4, v6, v4, v6, netip.IPv6Loopback()},
	} {
		t.Run(name, func(t *testing.T) {
			c := client{lookup: func(ctx context.Context, network, host string) ([]netip.Addr, error) {
				requireDeadline(ctx, t, 3*time.Second)
				if network != "ip" || host != "example.com." {
					t.Error("expected absolute dual-stack lookup")
				}
				if name == "error" {
					return answers, errors.New("example lookup error")
				}
				return answers, nil
			}, dial: func(context.Context, string, string) (net.Conn, error) {
				t.Error("dialed a rejected answer set")
				return nil, errors.New("example dial error")
			}}
			want := core.Invalid("source_url")
			if name == "empty" || name == "error" {
				want = ErrFailed
			}
			requireFailure(t, c, exampleURL, want)
		})
	}
}

func TestResolutionTimeoutIsFetchFailureWithoutDial(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := offline(t)
		c.lookup = func(ctx context.Context, _, _ string) ([]netip.Addr, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		start := time.Now()
		requireFailure(t, c, exampleURL, ErrFailed)
		if elapsed := time.Since(start); elapsed != 3*time.Second {
			t.Fatalf("DNS timeout after %v", elapsed)
		}
	})
}

func requireDeadline(ctx context.Context, t *testing.T, maxDuration time.Duration) {
	t.Helper()
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) > maxDuration || ctx.Err() != nil {
		t.Error("operation missing its bounded deadline")
	}
}
