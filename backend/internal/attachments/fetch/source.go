package fetch

import (
	"context"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func source(raw string) (*url.URL, bool) {
	if !fields.URL(raw) || !strings.HasPrefix(raw, "https://") || strings.Contains(raw, "#") {
		return nil, false
	}
	u, err := url.Parse(raw)
	if err != nil || strings.HasSuffix(u.Host, ":") || u.Port() != "" && u.Port() != "443" {
		return nil, false
	}
	return u, true
}

func (c client) resolve(ctx context.Context, u *url.URL) ([]netip.Addr, error) {
	host := u.Hostname()
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Is6() != strings.HasPrefix(u.Host, "[") || !public(ip) {
			return nil, core.Invalid("source_url")
		}
		return []netip.Addr{ip}, nil
	}
	host = strings.TrimSuffix(host, ".")
	if strings.ContainsAny(u.Host, "[]") || !domain(host) {
		return nil, core.Invalid("source_url")
	}
	// An absolute lookup prevents appending local search suffixes. Reject
	// the entire answer set before dialing if any result is unsuitable.
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ips, err := c.lookup(ctx, "ip", host+".")
	if err != nil || ctx.Err() != nil || len(ips) == 0 {
		return nil, ErrFailed
	}
	if len(ips) > 32 {
		return nil, core.Invalid("source_url")
	}
	for _, ip := range ips {
		if !public(ip) {
			return nil, core.Invalid("source_url")
		}
	}
	return ips, nil
}

var (
	label = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)
	tld   = regexp.MustCompile(`^([a-z]{2,63}|xn--[a-z0-9-]+)$`)
)

func domain(host string) bool {
	if len(host) > 253 || !strings.Contains(host, ".") {
		return false
	}
	var last string
	for part := range strings.SplitSeq(host, ".") {
		if !label.MatchString(part) {
			return false
		}
		last = part
	}
	last = strings.ToLower(last)
	switch last {
	case "alt", "arpa", "corp", "example", "home", "internal", "invalid", "lan", "local", "localdomain", "localhost", "onion", "test":
		return false
	}
	return tld.MatchString(last)
}

// IsGlobalUnicast includes private, reserved and documentation addresses.
// Exclude the remaining IANA special-purpose IPv4 blocks and Azure's host
// platform address. Reject mapped and zoned forms rather than rewriting them.
// https://www.iana.org/assignments/iana-ipv4-special-registry/
var excludedIPv4 = prefixes(
	"0.0.0.0/8", "100.64.0.0/10", "168.63.129.16/32",
	"192.0.0.0/24", "192.0.2.0/24", "192.31.196.0/24", "192.52.193.0/24",
	"192.88.99.0/24", "192.175.48.0/24", "198.18.0.0/15",
	"198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
)

// Accept only delegated IPv6 global unicast space. The special assignments
// inside these RIR allocations are checked separately below.
// https://www.iana.org/assignments/ipv6-unicast-address-assignments/
// https://www.iana.org/assignments/iana-ipv6-special-registry/
var delegatedIPv6 = prefixes(
	"2001:200::/23", "2001:400::/22", "2001:800::/21",
	"2001:1200::/23", "2001:1400::/22", "2001:1800::/21", "2001:2000::/19",
	"2001:4000::/21", "2001:4800::/22", "2001:4c00::/23", "2001:5000::/20",
	"2001:8000::/18", "2003::/18", "2400::/11", "2600::/12", "2610::/23",
	"2620::/23", "2630::/12", "2800::/12", "2a00::/11", "2c00::/12",
)

var excludedIPv6 = prefixes("2001:db8::/32", "2620:4f:8000::/48")

func prefixes(values ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(values))
	for i, value := range values {
		out[i] = netip.MustParsePrefix(value)
	}
	return out
}

func public(ip netip.Addr) bool {
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return false
	}
	if ip.Is4() {
		return !contains(excludedIPv4, ip)
	}
	return contains(delegatedIPv6, ip) && !contains(excludedIPv6, ip)
}

func contains(ranges []netip.Prefix, ip netip.Addr) bool {
	return slices.ContainsFunc(ranges, func(block netip.Prefix) bool { return block.Contains(ip) })
}
