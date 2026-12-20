package clientip

import (
	"net/netip"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const maxPeers = 4096

type peer struct {
	limiter *rate.Limiter
	seen    time.Time
}

// Quota bounds independent per-source buckets for one type of traffic.
type Quota struct {
	mu    sync.Mutex
	peers map[netip.Addr]*peer
	sweep time.Time
	limit rate.Limit
	burst int
}

// NewQuota creates a per-process quota. All callers use a refill period
// shorter than the idle eviction window.
func NewQuota(limit rate.Limit, burst int) *Quota {
	return &Quota{peers: make(map[netip.Addr]*peer), limit: limit, burst: burst}
}

// Allow admits one request and periodically reclaims idle sources.
func (q *Quota) Allow(addr netip.Addr, now time.Time) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !now.Before(q.sweep) {
		for key, p := range q.peers {
			if now.Sub(p.seen) >= 2*time.Minute {
				delete(q.peers, key)
			}
		}
		q.sweep = now.Add(time.Minute)
	}
	p := q.peers[addr]
	if p == nil {
		if len(q.peers) >= maxPeers {
			return false
		}
		p = &peer{limiter: rate.NewLimiter(q.limit, q.burst)}
		q.peers[addr] = p
	}
	// Share-token lookups can finish in a different order from arrival.
	// Never credit an interval twice or move the eviction clock backward.
	if now.Before(p.seen) {
		now = p.seen
	}
	p.seen = now
	return p.limiter.AllowN(now, 1)
}
