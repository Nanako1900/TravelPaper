package oauth

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/clientip"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func behindProxy(t *testing.T) *flow {
	t.Helper()
	f := setup()
	p, err := clientip.Parse("192.0.2.10")
	if err != nil {
		t.Fatal(err)
	}
	f.server.TrustedProxies = p
	f.handler = f.server.Handler()
	return f
}

func (f *flow) forwarded(r *http.Request, source string) *httptest.ResponseRecorder {
	r.RemoteAddr = "192.0.2.10:1234"
	r.Header.Set("X-Forwarded-For", source)
	return f.run(r)
}

func limited(t *testing.T, w *httptest.ResponseRecorder, retry string) {
	t.Helper()
	expectError(t, w, 429, "temporarily_unavailable")
	if w.Header().Get("Retry-After") != retry || w.Header().Get("Set-Cookie") != "" {
		t.Fatal("limited request needs a retry interval and must not issue a cookie")
	}
}

type lookupCounter struct {
	Store
	calls int
}

func (s *lookupCounter) FindClient(ctx context.Context, id string) (Client, error) {
	s.calls++
	return s.Store.FindClient(ctx, id)
}

func TestAuthorizationSharesQuotaBeforeParsingAndLookup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := behindProxy(t)
		choice := formFor(t, f.authorize(t))
		for i := range 59 {
			r := httptest.NewRequestWithContext(t.Context(), "GET", "/oauth/authorize?bad=%zz", nil)
			if i%2 == 0 {
				r.Method = "POST"
				r.Header.Set("Authorization", "Bearer invalid")
			}
			r.RemoteAddr = fmt.Sprintf("192.0.2.1:%d", i+1000)
			r.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i))
			if r.Method == "POST" {
				expectError(t, f.run(r), 403, "access_denied")
			} else {
				expectError(t, f.run(r), 400, "invalid_request")
			}
		}
		counter := &lookupCounter{Store: f.store}
		f.server.Store = counter
		session, sessions := f.server.Session, 0
		f.server.Session = func(r *http.Request) (core.Actor, string, error) {
			sessions++
			return session(r)
		}
		limited(t, f.authorize(t), "1")
		limited(t, f.run(f.decision(t, choice)), "1")
		if counter.calls != 0 || sessions != 0 || f.store.saves != 0 {
			t.Fatal("authorization quota checked too late")
		}
		r := httptest.NewRequestWithContext(t.Context(), "GET", "/oauth/authorize?bad=%zz", nil)
		limited(t, f.run(r), "1")
		limited(t, f.forwarded(r, "192.0.2.1"), "1")
		expectError(t, f.forwarded(r, "198.51.100.2"), 400, "invalid_request")
		time.Sleep(time.Second - time.Millisecond)
		limited(t, f.run(f.decision(t, choice)), "1")
		time.Sleep(time.Millisecond)
		object(t, f.run(f.decision(t, choice)), 200)
		limited(t, f.authorize(t), "1")
	})
}

func (f *flow) loginRequest(t *testing.T) *http.Request {
	return httptest.NewRequestWithContext(t.Context(), "GET", "/oauth/authorize?"+f.query.Encode(), nil)
}

func TestUnconfiguredProxyLoginCapacityAndConsent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := setup()
		for i := range 1024 {
			w := f.forwarded(f.loginRequest(t), fmt.Sprintf("198.51.100.%d", i%254+1))
			if w.Code != 302 {
				t.Fatalf("login %d returned %d, want 302", i+1, w.Code)
			}
		}
		limited(t, f.forwarded(f.loginRequest(t), "203.0.113.1"), "600")
		limited(t, f.run(f.loginRequest(t)), "600") // The pool is process-wide.

		// A signed-in visitor using the very same proxy can still complete consent.
		r := f.loginRequest(t)
		r.AddCookie(f.cookie)
		form := formFor(t, f.forwarded(r, "198.51.100.1"))
		object(t, f.forwarded(f.decision(t, form), "198.51.100.1"), 200)

		time.Sleep(10*time.Minute - time.Millisecond)
		limited(t, f.forwarded(f.loginRequest(t), "198.51.100.1"), "600")
		time.Sleep(time.Millisecond)
		if w := f.forwarded(f.loginRequest(t), "198.51.100.1"); w.Code != 302 {
			t.Fatalf("login after expiration returned %d, want 302", w.Code)
		}
	})
}

func TestUnconfiguredProxyAuthorizationByDirectPeer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := setup()
		get := func() *http.Request {
			return httptest.NewRequestWithContext(t.Context(), "GET", "/oauth/authorize?bad=%zz", nil)
		}
		for i := range 4096 {
			r := get()
			want := 400
			if i%2 == 0 {
				r.Method = "POST"
				r.Header.Set("Authorization", "Bearer invalid")
				want = 403
			}
			w := f.forwarded(r, fmt.Sprintf("198.51.100.%d", i%254+1))
			if w.Code != want {
				t.Fatalf("authorization %d returned %d, want %d", i+1, w.Code, want)
			}
		}
		limited(t, f.forwarded(get(), "203.0.113.1"), "1")
		limited(t, f.forwarded(f.decision(t, url.Values{}), "203.0.113.2"), "1")
		expectError(t, f.run(get()), 400, "invalid_request")
		time.Sleep(time.Second)
		for range 60 {
			expectError(t, f.forwarded(get(), "203.0.113.1"), 400, "invalid_request")
		}
		limited(t, f.forwarded(get(), "203.0.113.1"), "1")
	})
}

func TestLoginCapacityPerForwardedSourceExpiresAndReleasesOnResume(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := behindProxy(t)
		start := func(i int) *httptest.ResponseRecorder {
			return f.forwarded(f.loginRequest(t), fmt.Sprintf("198.51.100.%d, 2001:db8:1::%x", i, i))
		}
		first := start(1)
		if first.Code != 302 {
			t.Fatal("missing login redirect")
		}
		for i := 2; i <= 16; i++ {
			if w := start(i); w.Code != 302 {
				t.Fatalf("login %d returned %d", i, w.Code)
			}
		}
		limited(t, start(17), "600")
		if w := f.forwarded(f.loginRequest(t), "2001:db8:2::1"); w.Code != 302 {
			t.Fatal("one source blocked another behind the proxy")
		}
		u, err := url.Parse(first.Header().Get("Location"))
		if err != nil {
			t.Fatal("invalid login redirect")
		}
		res := first.Result()
		defer func() { _ = res.Body.Close() }()
		if len(res.Cookies()) != 1 {
			t.Fatal("missing login proof")
		}
		resume := httptest.NewRequestWithContext(t.Context(), "GET", u.Query().Get("return_to"), nil)
		resume.AddCookie(f.cookie)
		resume.AddCookie(res.Cookies()[0])
		formFor(t, f.run(resume))
		if w := start(18); w.Code != 302 {
			t.Fatal("resuming from a new network did not free a slot for the original source")
		}
		time.Sleep(10*time.Minute - time.Millisecond)
		limited(t, start(19), "600")
		time.Sleep(time.Millisecond)
		if w := start(20); w.Code != 302 {
			t.Fatal("expired logins still counted against their source")
		}
	})
}

func TestFullLoginPoolLeavesAuthenticatedConsentAvailable(t *testing.T) {
	f := behindProxy(t)
	for i := range 1024 {
		w := f.forwarded(f.loginRequest(t), fmt.Sprintf("198.51.100.%d", i/16+1))
		if w.Code != 302 {
			t.Fatalf("login %d returned %d", i+1, w.Code)
		}
	}
	form := formFor(t, f.authorize(t))
	object(t, f.run(f.decision(t, form)), 200)
	limited(t, f.forwarded(f.loginRequest(t), "198.51.100.65"), "600")
}

func TestConcurrentAnonymousAuthorizationBoundsOneSource(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := behindProxy(t)
		out := make(chan int, 72)
		var group sync.WaitGroup
		for range cap(out) {
			group.Go(func() { out <- f.run(f.loginRequest(t)).Code })
		}
		group.Wait()
		close(out)
		var redirects int
		for status := range out {
			switch status {
			case 302:
				redirects++
			case 429:
			default:
				t.Fatalf("unexpected login status %d", status)
			}
		}
		if redirects != 16 {
			t.Fatalf("accepted %d simultaneous logins, want 16", redirects)
		}
		limited(t, f.authorize(t), "1")
		time.Sleep(time.Second)
		formFor(t, f.authorize(t))
	})
}

func TestUnconfiguredProxyRegistrationByDirectPeer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := setup()
		input := stringJSON(t, metadata())
		request := func() *http.Request {
			return postRequest(t, "/oauth/register", "application/json", input)
		}
		for i := range 12 {
			object(t, f.forwarded(request(), fmt.Sprintf("198.51.100.%d", i+1)), 201)
		}
		limited(t, f.forwarded(request(), "203.0.113.1"), "6")
		object(t, f.run(request()), 201)
		time.Sleep(6*time.Second - time.Millisecond)
		limited(t, f.forwarded(request(), "203.0.113.1"), "6")
		time.Sleep(time.Millisecond)
		object(t, f.forwarded(request(), "203.0.113.1"), 201)
		limited(t, f.forwarded(request(), "203.0.113.1"), "6")
	})
}

func TestRegistrationQuotaBySourceAndRefill(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := behindProxy(t)
		input := stringJSON(t, metadata())
		request := func() *http.Request {
			return postRequest(t, "/oauth/register", "application/json", input)
		}
		for i := range 12 {
			r := request()
			r.Header.Set("X-Forwarded-For", fmt.Sprintf("203.0.113.%d", i))
			object(t, f.run(r), 201)
		}
		limited(t, f.run(request()), "6")
		limited(t, f.forwarded(request(), "192.0.2.1"), "6")
		for i := range 12 {
			object(t, f.forwarded(request(), fmt.Sprintf("203.0.113.%d, 198.51.100.1", i)), 201)
		}
		limited(t, f.forwarded(request(), "198.51.100.1"), "6")
		object(t, f.forwarded(request(), "198.51.100.2"), 201)
		time.Sleep(6*time.Second - time.Millisecond)
		limited(t, f.run(request()), "6")
		time.Sleep(time.Millisecond)
		object(t, f.run(request()), 201)
		limited(t, f.run(request()), "6")
	})
}

func TestRegistrationStorageLimitReturnsRetryableOAuthError(t *testing.T) {
	f := setup()
	before := f.store.client.ID
	f.store.fail = fmt.Errorf("registration quota: %w", &core.Error{Code: core.RateLimited})
	limited(t, f.register(t, metadata()), "60")
	if before != f.store.client.ID {
		t.Fatal("failed registration changed the current client")
	}
}
