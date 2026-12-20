package web

import (
	"net/netip"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Limit the anonymous entry point before looking up a grant. Photos use
// their own allowance so one illustrated page cannot exhaust the book quota.
// Use the direct peer only. Forwarding headers are untrusted.
const maxSharePeers = 4096

type sharePeer struct {
	book, photo *rate.Limiter
	seen        time.Time
}

type shareQuota struct {
	mu    sync.Mutex
	peers map[netip.Addr]*sharePeer
	sweep time.Time
}

func peer(remote string) netip.Addr {
	ap, err := netip.ParseAddrPort(remote)
	if err != nil {
		return netip.Addr{}
	}
	addr := ap.Addr().Unmap()
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().Addr()
	}
	return addr
}

func (q *shareQuota) allow(remote string, photo bool, now time.Time) bool {
	addr := peer(remote)
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.peers == nil {
		q.peers = make(map[netip.Addr]*sharePeer)
	}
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
		if len(q.peers) >= maxSharePeers {
			return false
		}
		p = &sharePeer{book: rate.NewLimiter(1, 60), photo: rate.NewLimiter(3, 180)}
		q.peers[addr] = p
	}
	p.seen = now
	limiter := p.book
	if photo {
		limiter = p.photo
	}
	return limiter.AllowN(now, 1)
}
