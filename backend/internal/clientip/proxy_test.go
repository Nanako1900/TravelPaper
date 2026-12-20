package clientip

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestSourceHonorsOnlyForwardingChainFromConfiguredHops(t *testing.T) {
	const list = "192.0.2.10, 192.0.2.128/25,2001:db8:1::a"
	p, err := Parse(list)
	if err != nil {
		t.Fatal(err)
	}
	direct, err := Parse("")
	if err != nil || direct != nil {
		t.Fatal("empty settings must trust no proxies")
	}
	for _, tc := range []struct {
		name    string
		proxies *Proxies
		remote  string
		headers []string
		want    string
	}{
		{"default ignores all", direct, "192.0.2.10:3123", []string{"198.51.100.5"}, "192.0.2.10"},
		{"direct forgery", p, "192.0.2.127:321", []string{"198.51.100.5,192.0.2.10"}, "192.0.2.127"},
		{"malformed remote", p, "invalid", []string{"198.51.100.5"}, "invalid IP"},
		{"no header", p, "192.0.2.10:90", nil, "192.0.2.10"},
		{"chain", p, "192.0.2.10:90", []string{"198.51.100.4, 192.0.2.128"}, "198.51.100.4"},
		{"multiple lines", p, "[2001:db8:1::a]:90", []string{"203.0.113.5, 198.51.100.5", "192.0.2.139,192.0.2.10"}, "198.51.100.5"},
		{"ignore forged prefix", p, "192.0.2.10:90", []string{"ignored, 198.51.100.4 \t,192.0.2.128"}, "198.51.100.4"},
		{"only trusted addresses", p, "192.0.2.10:90", []string{"192.0.2.150"}, "192.0.2.10"},
		{"invalid hop", p, "192.0.2.10:90", []string{"198.51.100.5, unknown, 192.0.2.128"}, "192.0.2.10"},
		{"empty hop", p, "192.0.2.10:90", []string{"198.51.100.5, "}, "192.0.2.10"},
		{"zone", p, "192.0.2.10:90", []string{"fe80::9%zone"}, "192.0.2.10"},
		{"mapped unspecified", p, "192.0.2.10:90", []string{"198.51.100.5, ::ffff:0.0.0.0, 192.0.2.128"}, "192.0.2.10"},
		{"mapped multicast", p, "192.0.2.10:90", []string{"::ffff:224.0.0.1"}, "192.0.2.10"},
		{"mapped zone", p, "192.0.2.10:90", []string{"::ffff:198.51.100.4%zone"}, "192.0.2.10"},
		{"mapped", p, "[::ffff:192.0.2.10]:80", []string{"::ffff:198.51.100.4"}, "198.51.100.4"},
		{"ipv6 client prefix", p, "192.0.2.10:90", []string{"2001:db8:9::f"}, "2001:db8:9::"},
		{"ipv6 exact trust", p, "[2001:db8:1::b]:90", []string{"198.51.100.5"}, "2001:db8:1::"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)
			req.RemoteAddr = tc.remote
			for _, line := range tc.headers {
				req.Header.Add("X-Forwarded-For", line)
			}
			req.Header.Set("X-Real-IP", "203.0.113.8")
			req.Header.Set("Forwarded", "for=203.0.113.7")
			if got := tc.proxies.Source(req).String(); got != tc.want {
				t.Errorf("source %s, want %s", got, tc.want)
			}
		})
	}
}

func TestRejectMisconfiguredProxyList(t *testing.T) {
	for _, bad := range []string{" ", ",", "*", "192.0.2.1,", "0.0.0.0/0", "::/0", "192.0.2.1/24", "::ffff:192.0.2.0/120", "fe80::a%zone", "192.0.2.1:8080", "192.0.2.1,unknown", "::", "224.0.0.1"} {
		if p, err := Parse(bad); p != nil || !errors.Is(err, errProxies) {
			t.Errorf("expected configuration error for %q, got %v", bad, err)
		}
	}
}

func TestQuotaBoundsPeerStateAndReclaimsIdleEntries(t *testing.T) {
	q := NewQuota(1, 60)
	now := time.Now()
	for i := range maxPeers {
		if !q.Allow(netip.MustParseAddr(fmt.Sprintf("2001:db8:%x::", i)), now) {
			t.Fatal("unexpected early eviction")
		}
	}
	a := netip.MustParseAddr("192.0.2.1")
	if q.Allow(a, now) || len(q.peers) != maxPeers {
		t.Fatal("peer cap not enforced")
	}
	if !q.Allow(netip.MustParseAddr("2001:db8:1::"), now.Add(time.Minute)) {
		t.Fatal("evicted an existing quota")
	}
	if !q.Allow(a, now.Add(2*time.Minute)) || len(q.peers) != 2 {
		t.Fatal("expected only the recently active and new peers")
	}
}

func TestQuotaCannotRefillTwiceWhenLookupsFinishOutOfOrder(t *testing.T) {
	q := NewQuota(1, 2)
	client := netip.MustParseAddr("192.0.2.1")
	start := time.Unix(42, 0)
	later := start.Add(time.Second)
	if !q.Allow(client, later) || !q.Allow(client, start) {
		t.Fatal("requests within the initial burst should be admitted")
	}
	if q.Allow(client, later) {
		t.Fatal("a delayed lookup rewound the refill clock")
	}
	if q.Allow(client, later.Add(time.Second-time.Millisecond)) || !q.Allow(client, later.Add(time.Second)) {
		t.Fatal("refill must start from the newest request")
	}
}
