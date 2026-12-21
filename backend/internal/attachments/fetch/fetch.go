// Package fetch reads public HTTPS attachments for authorized MCP uploads.
// It does not store URLs or accept caller-supplied headers or credentials.
package fetch

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// ErrTooLarge indicates that the declared or received file exceeds the upload limit.
var ErrTooLarge = errors.New("attachment too large")

// ErrFailed distinguishes a failed retrieval from a forbidden address.
// Never wrap transport errors here. They may contain a URL or response data.
var ErrFailed = fmt.Errorf("source fetch failed: %w", core.Invalid("source_url"))

type client struct {
	lookup func(context.Context, string, string) ([]netip.Addr, error)
	dial   func(context.Context, string, string) (net.Conn, error)
	roots  *x509.CertPool
}

// Get returns untrusted bytes and the normalized declared media type. The
// upload path must still decode the bytes and check any declared types.
func Get(ctx context.Context, rawURL string) ([]byte, string, error) {
	resolver := &net.Resolver{PreferGo: true, StrictErrors: true}
	dialer := &net.Dialer{Timeout: 2 * time.Second}
	return client{lookup: resolver.LookupNetIP, dial: dialer.DialContext}.get(ctx, rawURL)
}

func (c client) get(ctx context.Context, rawURL string) ([]byte, string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	u, ok := source(rawURL)
	if !ok {
		return nil, "", core.Invalid("source_url")
	}
	if ctx.Err() != nil {
		return nil, "", ErrFailed
	}
	ips, err := c.resolve(ctx, u)
	if err != nil {
		return nil, "", err
	}
	// One RoundTrip on a fresh transport. Never follow Location, forward
	// cookies, honor proxy settings, or reuse a previous DNS decision.
	req := &http.Request{Method: http.MethodGet, URL: u, Host: u.Host, Header: make(http.Header)}
	req.Header.Set("User-Agent", "TravelPaper/1.0.0 (https://github.com/Nanako1900/TravelPaper)")
	req.Header.Set("Accept-Encoding", "identity")
	transport := c.transport(ctx, u.Hostname(), ips)
	resp, err := transport.RoundTrip(req.WithContext(ctx))
	if err != nil {
		return nil, "", ErrFailed
	}
	defer func() { _ = resp.Body.Close() }()
	return readResponse(ctx, resp)
}

func (c client) transport(ctx context.Context, host string, ips []netip.Addr) *http.Transport {
	return &http.Transport{
		TLSClientConfig: &tls.Config{
			ServerName: host, RootCAs: c.roots, MinVersion: tls.VersionTLS12,
		},
		DisableKeepAlives:      true,
		DisableCompression:     true,
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  5 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
		DialContext: func(_ context.Context, network, address string) (net.Conn, error) {
			if network != "tcp" || address != net.JoinHostPort(host, "443") {
				return nil, core.Invalid("source_url")
			}
			// Transport may detach its dial context from request cancellation.
			// Only dial numeric addresses on this request's original deadline.
			dialCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			for _, ip := range ips[:min(4, len(ips))] {
				if dialCtx.Err() != nil {
					break
				}
				conn, err := c.dial(dialCtx, "tcp", netip.AddrPortFrom(ip, 443).String())
				if err == nil {
					return conn, nil
				}
			}
			return nil, ErrFailed
		},
	}
}

func readResponse(ctx context.Context, resp *http.Response) ([]byte, string, error) {
	if resp.StatusCode != http.StatusOK {
		return nil, "", ErrFailed
	}
	if resp.ContentLength > object.MaxFileBytes {
		return nil, "", ErrTooLarge
	}
	media, ok := contentType(resp.Header)
	if !ok {
		return nil, "", ErrFailed
	}
	var buf bytes.Buffer
	if resp.ContentLength > 0 {
		buf.Grow(int(resp.ContentLength) + bytes.MinRead)
	}
	n, err := buf.ReadFrom(io.LimitReader(resp.Body, object.MaxFileBytes+1))
	if n > object.MaxFileBytes {
		return nil, "", ErrTooLarge
	}
	if err != nil || ctx.Err() != nil || n == 0 || resp.ContentLength >= 0 && n != resp.ContentLength {
		return nil, "", ErrFailed
	}
	return buf.Bytes(), media, nil
}

func contentType(h http.Header) (string, bool) {
	enc := h.Values("Content-Encoding")
	if len(enc) > 1 || len(enc) == 1 && !strings.EqualFold(enc[0], "identity") {
		return "", false
	}
	values := h.Values("Content-Type")
	if len(values) == 0 {
		return "", true
	}
	if len(values) != 1 {
		return "", false
	}
	media, _, err := mime.ParseMediaType(values[0])
	if err != nil {
		return "", false
	}
	switch media {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "application/pdf", "application/octet-stream":
		return media, true
	default:
		return "", false
	}
}
