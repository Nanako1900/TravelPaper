package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

// The runtime image has no shell or curl. Probe the local listener directly,
// without proxies, redirects, session credentials or a second database pool.
func healthcheck(ctx context.Context, addr string) int {
	endpoint, ok := localProbe(addr)
	if !ok {
		return 1
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 1
	}
	client := &http.Client{
		Timeout:       4 * time.Second,
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return 1
	}
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, 64))
	closeErr := resp.Body.Close()
	if resp.StatusCode != http.StatusOK || readErr != nil || closeErr != nil || len(data) == 64 || strings.TrimSpace(string(data)) != `{"status":"ok"}` {
		return 1
	}
	return 0
}

func localProbe(addr string) (string, bool) {
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	host, p, err := net.SplitHostPort(addr)
	port, parseErr := strconv.ParseUint(p, 10, 16)
	if err != nil || parseErr != nil || port == 0 {
		return "", false
	}
	switch host {
	case "", "0.0.0.0", "localhost":
		host = "127.0.0.1"
	case "::":
		host = "::1"
	default:
		ip, ipErr := netip.ParseAddr(host)
		if ipErr != nil || !ip.IsLoopback() || ip.Zone() != "" {
			return "", false
		}
		host = ip.Unmap().String()
	}
	return "http://" + net.JoinHostPort(host, p) + "/api/v1/readyz", true
}
