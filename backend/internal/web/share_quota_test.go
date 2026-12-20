package web

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/clientip"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestShareQuotaSeparatesPhotosTokensAndPeersAndRefills(t *testing.T) {
	now := time.Now()
	req := httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)
	source := func(remote string) netip.Addr {
		req.RemoteAddr = remote
		var p *clientip.Proxies
		return p.Source(req)
	}
	for _, tc := range []struct {
		q      shareQuota
		burst  int
		period time.Duration
	}{{newShareQuota(1, 60), 60, time.Second}, {newShareQuota(3, 180), 180, time.Second/3 + time.Nanosecond}} {
		for _, valid := range []bool{false, true} {
			for i := range tc.burst {
				if tc.q.charge(source(fmt.Sprintf("192.0.2.1:%d", i)), valid, now) != nil {
					t.Fatalf("refused request %d of %d", i+1, tc.burst)
				}
			}
			for _, err := range []error{
				tc.q.charge(source("[::ffff:192.0.2.1]:20"), valid, now),
				tc.q.charge(source("192.0.2.1:19"), valid, now.Add(tc.period-time.Millisecond)),
			} {
				if problem, ok := errors.AsType[*core.Error](err); !ok || problem.Code != core.RateLimited {
					t.Error("peer escaped quota before refill")
				}
			}
			if tc.q.charge(source("192.0.2.1:32"), valid, now.Add(tc.period)) != nil || tc.q.charge(source("192.0.2.2:21"), valid, now) != nil {
				t.Error("missing per-address refill")
			}
		}
	}
}

func TestShareQuotaFullInvalidPeerMapDoesNotBlockValidReaders(t *testing.T) {
	q := newShareQuota(1, 60)
	now := time.Now()
	for i := range 4096 {
		if q.charge(netip.MustParseAddr(fmt.Sprintf("2001:db8:%x::", i)), false, now) != nil {
			t.Fatal("unexpected early eviction")
		}
	}
	a := netip.MustParseAddr("192.0.2.1")
	if q.charge(a, false, now) == nil || q.charge(a, true, now) != nil {
		t.Fatal("invalid traffic consumed the valid peer map")
	}
}

func TestConcurrentAnonymousRequestsShareOneQuota(t *testing.T) {
	q := newShareQuota(1, 60)
	now := time.Now()
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for range 200 {
		wg.Go(func() {
			if q.charge(netip.MustParseAddr("192.0.2.2"), true, now) == nil {
				allowed.Add(1)
			}
		})
	}
	wg.Wait()
	if allowed.Load() != 60 {
		t.Errorf("allowed %d", allowed.Load())
	}
}
