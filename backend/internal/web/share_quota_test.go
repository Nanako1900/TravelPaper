package web

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestShareQuotaSeparatesPhotosAndPeersAndRefills(t *testing.T) {
	var q shareQuota
	now := time.Now()
	for _, test := range []struct {
		photo  bool
		burst  int
		period time.Duration
	}{{false, 60, time.Second}, {true, 180, time.Second/3 + time.Nanosecond}} {
		for i := range test.burst {
			if !q.allow(fmt.Sprintf("192.0.2.1:%d", i), test.photo, now) {
				t.Fatalf("refused request %d of %d", i+1, test.burst)
			}
		}
		if q.allow("[::ffff:192.0.2.1]:20", test.photo, now) || q.allow("192.0.2.1:19", test.photo, now.Add(test.period-time.Millisecond)) {
			t.Error("peer escaped quota before refill")
		}
		if !q.allow("192.0.2.1:32", test.photo, now.Add(test.period)) || !q.allow("192.0.2.2:21", test.photo, now) {
			t.Error("missing per-address refill")
		}
	}
}

func TestShareQuotaBoundsPeerStateAndReclaimsIdleEntries(t *testing.T) {
	var q shareQuota
	now := time.Now()
	for i := range maxSharePeers {
		if !q.allow(fmt.Sprintf("[2001:db8:%x::1]:80", i), false, now) {
			t.Fatal("unexpected early eviction")
		}
	}
	if q.allow("192.0.2.1:123", false, now) || len(q.peers) != maxSharePeers {
		t.Fatal("peer cap not enforced")
	}
	if !q.allow("[2001:db8:1::2]:80", false, now.Add(time.Minute)) {
		t.Fatal("IPv6 prefix did not share a quota")
	}
	if !q.allow("192.0.2.1:123", false, now.Add(2*time.Minute)) || len(q.peers) != 2 {
		t.Fatal("expected only the recently active and new peers")
	}
}

func TestConcurrentAnonymousRequestsShareOneQuota(t *testing.T) {
	var q shareQuota
	now := time.Now()
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for i := range 200 {
		wg.Go(func() {
			if q.allow(fmt.Sprintf("192.0.2.2:%d", i), false, now) {
				allowed.Add(1)
			}
		})
	}
	wg.Wait()
	if allowed.Load() != 60 {
		t.Errorf("allowed %d", allowed.Load())
	}
}
