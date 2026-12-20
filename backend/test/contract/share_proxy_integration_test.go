//go:build integration

package contract_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/clientip"
	"github.com/Nanako1900/TravelPaper/backend/internal/config"
)

type shareProxyClient struct {
	s     *site
	proxy *httptest.Server
	sent  int
}

// Each listener represents one client network, without requiring a second
// loopback address or IPv6. The proxy appends the listener's fixed address
// after any untrusted prefix. Both proxies reach the same backend over TCP.
func newShareProxyClient(t *testing.T, s *site, origin *httptest.Server, source string) *shareProxyClient {
	t.Helper()
	target, err := url.Parse(origin.URL)
	if err != nil {
		t.Fatal("invalid local origin")
	}
	proxy := httptest.NewServer(&httputil.ReverseProxy{
		Transport: origin.Client().Transport,
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target)
			chain := append(r.In.Header.Values("X-Forwarded-For"), source)
			r.Out.Header.Set("X-Forwarded-For", strings.Join(chain, ", "))
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			t.Errorf("loopback proxy error %T", err)
			w.WriteHeader(http.StatusBadGateway)
		},
	})
	t.Cleanup(proxy.Close)
	proxy.Client().Timeout = 10 * time.Second
	proxy.Client().CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &shareProxyClient{s: s, proxy: proxy}
}

// An empty token requests a fresh, correctly encoded but unknown 256-bit grant.
func (c *shareProxyClient) read(t *testing.T, token string, photo sharePhoto) int {
	t.Helper()
	if token == "" {
		var raw [32]byte
		rand.Read(raw[:])
		token = base64.RawURLEncoding.EncodeToString(raw[:])
	}
	op, path := "getPublicBook", publicSchemaPhotos+token
	if photo.id != "" {
		op, path = "getPublicPhoto", path+"/photos/"+photo.id
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, c.proxy.URL+path, nil)
	if err != nil {
		t.Fatal("invalid local share request")
	}
	c.sent++
	req.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", 1+c.sent%254))
	resp, err := c.proxy.Client().Do(req)
	if err != nil {
		t.Fatalf("%s via loopback proxy failed (%T)", op, err)
	}
	w := httptest.NewRecorder()
	maps.Copy(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	_, readErr := io.Copy(w, resp.Body)
	if closeErr := resp.Body.Close(); readErr != nil || closeErr != nil {
		t.Fatal("failed to read complete proxy response")
	}
	shareHeaders(t, w.Header(), op, w.Code)
	switch w.Code {
	case 200:
		got := c.s.check(t, op, w, 200)
		if photo.id == "" && got.body["title"] != "示例之旅" || photo.id != "" && !bytes.Equal(w.Body.Bytes(), photo.file) {
			t.Fatal("wrong public book or photo")
		}
	case 404:
		wantProblem(t, c.s.check(t, op, w, 404), "not_found", nil)
	case 429:
		wantProblem(t, c.s.check(t, op, w, 429), "rate_limited", nil)
	default:
		t.Fatalf("unexpected %s status %d", op, w.Code)
	}
	return w.Code
}

// Real time may replenish the bucket during a burst. Check the minimum
// capacity and observe throttling without depending on the exact request.
func (c *shareProxyClient) exhaust(t *testing.T, token string, photo sharePhoto, remaining int) {
	t.Helper()
	want := 404
	if token != "" {
		want = 200
	}
	for n := range 2 * remaining {
		status := c.read(t, token, photo)
		if status == 429 && n >= remaining {
			t.Logf("source A received %d responses with HTTP %d, then HTTP %d", n, want, status)
			return
		}
		if status != want {
			t.Fatalf("source A request %d returned %d, want %d", n+1, status, want)
		}
	}
	t.Fatal("changing the untrusted forwarding prefix evaded throttling")
}

func TestB6ShareReverseProxyIsolatesSourcesAndTokens(t *testing.T) {
	proxies, err := clientip.Parse("127.0.0.1,::1")
	if err != nil {
		t.Fatal("invalid loopback proxy configuration")
	}
	s := newSite(t, config.Config{AuthMode: "dev", PublicURL: "http://127.0.0.1:8080",
		SessionSecret: rand.Text() + rand.Text(), TrustedProxies: proxies})
	owner := s.login(t, "阿树")
	book := textField(t, s.call(t, owner, "createBook", "", exampleBook, 201).body, "id")
	cover := uploadSharePhoto(t, s, owner, book, "book", book, "own", 1)
	token := newShareToken(t, saveShare(t, s, owner, book, 0, openShare))
	origin := httptest.NewServer(s.handler)
	t.Cleanup(origin.Close)
	a := newShareProxyClient(t, s, origin, "192.0.2.1")
	b := newShareProxyClient(t, s, origin, "192.0.2.2")
	for _, tc := range []struct {
		name  string
		photo sharePhoto
		burst int
	}{{"book", sharePhoto{}, 60}, {"photo", cover, 180}} {
		t.Run(tc.name, func(t *testing.T) {
			a.exhaust(t, "", tc.photo, tc.burst)
			validA := a.read(t, token, tc.photo)
			invalidB, validB := b.read(t, "", tc.photo), b.read(t, token, tc.photo)
			t.Logf("after invalid requests from A, A valid %d, B invalid %d, B valid %d", validA, invalidB, validB)
			if validA != 200 || invalidB != 404 || validB != 200 {
				t.Fatal("invalid traffic consumed the valid allowance or another source's allowance")
			}
			a.exhaust(t, token, tc.photo, tc.burst-1)
			validB = b.read(t, token, tc.photo)
			t.Logf("after valid requests from A, B valid %d", validB)
			if validB != 200 {
				t.Fatal("one source throttled another reader of the same share")
			}
		})
	}
	next := b.checkRotationAndExpiry(t, owner, book, token, cover)
	origin.Close()
	shareLogs(t, s, book, owner.token, owner.csrf, token, next, cover.id)
}

func (c *shareProxyClient) checkRotationAndExpiry(t *testing.T, owner browser, book, token string, cover sharePhoto) string {
	t.Helper()
	next := newShareToken(t, saveShare(t, c.s, owner, book, 1, `{"rotate":true}`), token)
	for _, photo := range []sharePhoto{{}, cover} {
		old, current := c.read(t, token, photo), c.read(t, next, photo)
		if old != 404 || current != 200 {
			t.Fatalf("source B after rotation received old %d, new %d, want 404 and 200", old, current)
		}
	}
	saveShare(t, c.s, owner, book, 2, `{"expires_at":"2000-01-01T15:00:00Z"}`)
	expiredBook, expiredPhoto := c.read(t, next, sharePhoto{}), c.read(t, next, cover)
	if expiredBook != 404 || expiredPhoto != 404 {
		t.Fatalf("source B after expiry received book %d, photo %d, want both 404", expiredBook, expiredPhoto)
	}
	return next
}

func TestB6ShareUntrustedProxyCannotSplitDirectPeerQuota(t *testing.T) {
	s := devSite(t)
	origin := httptest.NewServer(s.handler)
	t.Cleanup(origin.Close)
	clients := []*shareProxyClient{
		newShareProxyClient(t, s, origin, "192.0.2.1"),
		newShareProxyClient(t, s, origin, "192.0.2.2"),
	}
	// Both paths have the same direct peer. Stop before either individual
	// forwarded address has sent enough traffic to reach its own quota.
	for n := range 100 {
		status := clients[n%2].read(t, "", sharePhoto{})
		if status == 429 && n >= 60 {
			t.Logf("untrusted proxy, alternating sources A and B received %d responses with HTTP 404, then HTTP %d", n, status)
			return
		}
		if status != 404 {
			t.Fatalf("untrusted proxy request %d returned %d, want 404", n+1, status)
		}
	}
	t.Fatal("forwarding headers changed the quota without trusted proxies")
}
