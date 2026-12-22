// Package mcp exposes the travel book core over authenticated Streamable HTTP.
package mcp

import (
	"context"
	"crypto/sha256"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Resolver checks only TravelPaper access token digests.
type Resolver interface {
	ResolveToken(context.Context, [32]byte) (core.Actor, error)
}

const (
	requestsPerMinute    = 120
	maxActiveConnections = 4096
)

// Access is shared by /mcp and the Bearer form of the REST API. No session
// cookie or supplied account identifier can expand a token's permissions.
type Access struct {
	store   Resolver
	now     func() time.Time
	mu      sync.Mutex
	windows map[string]*window
}
type window struct {
	times [requestsPerMinute]time.Time
	next  int
	last  time.Time
}

// NewAccess creates a rolling one-minute quota for each connection.
func NewAccess(store Resolver) *Access {
	return &Access{store: store, now: time.Now, windows: make(map[string]*window)}
}

func (a *Access) allow(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	b := a.windows[id]
	if b == nil {
		if len(a.windows) >= maxActiveConnections {
			for key, w := range a.windows {
				if now.Sub(w.last) >= time.Minute {
					delete(a.windows, key)
				}
			}
			if len(a.windows) >= maxActiveConnections {
				return false
			}
		}
		b = &window{}
		a.windows[id] = b
	}
	if old := b.times[b.next]; !old.IsZero() && now.Sub(old) < time.Minute {
		return false
	}
	b.times[b.next] = now
	b.next = (b.next + 1) % len(b.times)
	b.last = now
	return true
}

// Authenticate re-reads the grant for every request, including JSON-RPC
// discovery. Quotas use the grant ID and survive a token refresh.
func (a *Access) Authenticate(r *http.Request) (core.Actor, error) {
	raw, ok := account.Bearer(r)
	if !ok {
		return core.Actor{}, &core.Error{Code: core.Unauthenticated}
	}
	return a.AuthenticateToken(r.Context(), raw)
}

// AuthenticateToken applies the same connection checks and quota to a REST
// Bearer parsed by the shared header reader. No native token reaches the AI store.
func (a *Access) AuthenticateToken(ctx context.Context, raw string) (core.Actor, error) {
	invalid := &core.Error{Code: core.Unauthenticated}
	if raw == "" || strings.HasPrefix(raw, account.AppTokenPrefix) {
		return core.Actor{}, invalid
	}
	actor, err := a.store.ResolveToken(ctx, sha256.Sum256([]byte(raw)))
	if err != nil {
		return core.Actor{}, err
	}
	if actor.Via != core.MCP || actor.Connection == nil || !core.ValidID(actor.AIConnectionID) || !core.ValidID(actor.UserID) {
		return core.Actor{}, invalid
	}
	if !a.allow(actor.AIConnectionID) {
		return core.Actor{}, &core.Error{Code: core.RateLimited}
	}
	return actor, nil
}
