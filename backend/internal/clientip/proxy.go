// Package clientip identifies rate-limit subjects behind configured proxies.
package clientip

import (
	"errors"
	"net/http"
	"net/netip"
	"strings"
)

// Proxies is immutable. A nil list trusts no forwarding headers.
type Proxies struct{ prefixes []netip.Prefix }

// Parse accepts comma-separated IP addresses and CIDRs. A malformed list
// must stop startup, never silently change the trusted boundary.
func Parse(raw string) (*Proxies, error) {
	if raw == "" {
		return nil, nil
	}
	p := new(Proxies)
	for item := range strings.SplitSeq(raw, ",") {
		part := strings.TrimSpace(item)
		prefix, err := netip.ParsePrefix(part)
		if err != nil {
			addr, e := netip.ParseAddr(part)
			if e != nil || addr.Zone() != "" {
				return nil, errProxies
			}
			addr = addr.Unmap()
			prefix = netip.PrefixFrom(addr, addr.BitLen())
		}
		if prefix.Addr().Is4In6() || prefix != prefix.Masked() || prefix.Addr().IsUnspecified() || prefix.Addr().IsMulticast() {
			return nil, errProxies
		}
		p.prefixes = append(p.prefixes, prefix)
	}
	return p, nil
}

var errProxies = errors.New("TRUSTED_PROXIES must list trusted IPs or network prefixes separated by commas")

func (p *Proxies) trusts(addr netip.Addr) bool {
	if p != nil {
		for _, prefix := range p.prefixes {
			if prefix.Contains(addr) {
				return true
			}
		}
	}
	return false
}

// Source walks only the part of the chain vouched for by trusted peers.
// The first untrusted hop owns any earlier text. Never consult that text,
// X-Real-IP, Forwarded or an origin inferred from Host.
func (p *Proxies) Source(r *http.Request) netip.Addr {
	remote, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	direct := remote.Addr().WithZone("").Unmap()
	if p.trusts(direct) {
		lines := r.Header.Values("X-Forwarded-For")
		for i := len(lines) - 1; i >= 0; i-- {
			line := lines[i]
			for {
				pos := strings.LastIndexByte(line, ',')
				addr, e := netip.ParseAddr(strings.Trim(line[pos+1:], " \t"))
				if e != nil || addr.Zone() != "" {
					return sourceKey(direct)
				}
				addr = addr.Unmap()
				if addr.IsUnspecified() || addr.IsMulticast() {
					return sourceKey(direct)
				}
				if !p.trusts(addr) {
					return sourceKey(addr)
				}
				if pos < 0 {
					break
				}
				line = line[:pos]
			}
		}
	}
	return sourceKey(direct)
}

// Group IPv6 privacy addresses only after checking the exact proxy address.
func sourceKey(a netip.Addr) netip.Addr {
	if a.Is6() {
		return netip.PrefixFrom(a, 64).Masked().Addr()
	}
	return a
}
