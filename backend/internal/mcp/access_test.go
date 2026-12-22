package mcp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

type testGrant struct {
	actor  core.Actor
	digest [32]byte
	err    error
}

func (g *testGrant) ResolveToken(_ context.Context, digest [32]byte) (core.Actor, error) {
	if g.digest != digest {
		return core.Actor{}, &core.Error{Code: core.Unauthenticated}
	}
	return g.actor, g.err
}

func authorized(t *testing.T) (*testGrant, *http.Request) {
	token := rand.Text()
	grant := &testGrant{digest: sha256.Sum256([]byte(token)), actor: core.Actor{
		UserID: core.NewID(), Via: core.MCP, AIConnectionID: core.NewID(), Connection: &core.Connection{Write: true},
	}}
	r := httptest.NewRequestWithContext(t.Context(), "POST", "https://example.org/mcp", nil)
	r.Header.Set("Authorization", "bEaRer "+token)
	return grant, r
}

func TestBearerOnlyAcceptsOneHeaderAndAResolvedMCPActor(t *testing.T) {
	g, r := authorized(t)
	a := NewAccess(g)
	actor, err := a.Authenticate(r)
	if err != nil || actor != g.actor {
		t.Fatal("valid Bearer did not resolve the expected actor")
	}
	reject := func(req *http.Request) {
		t.Helper()
		_, bad := a.Authenticate(req)
		if problem, ok := errors.AsType[*core.Error](bad); !ok || problem.Code != core.Unauthenticated {
			t.Fatal("expected unauthenticated")
		}
	}
	header := r.Header.Get("Authorization")
	for _, values := range [][]string{nil, {header, header}, {"Basic " + strings.TrimPrefix(header, "bEaRer ")}, {"Bearer "}, {"Bearer " + rand.Text()}} {
		q := r.Clone(t.Context())
		q.Header["Authorization"] = values
		reject(q)
	}
	r.URL.RawQuery = "access_token=" + rand.Text()
	reject(r)
	r.URL.RawQuery = ""
	correct := g.actor
	for _, edit := range []func(*core.Actor){
		func(a *core.Actor) { a.Via = core.Web }, func(a *core.Actor) { a.Connection = nil },
		func(a *core.Actor) { a.UserID = "invalid" }, func(a *core.Actor) { a.AIConnectionID = "invalid" },
	} {
		g.actor = correct
		edit(&g.actor)
		reject(r)
	}
	g.actor = correct
	g.err = fs.ErrInvalid
	if _, err = a.Authenticate(r); !errors.Is(err, fs.ErrInvalid) {
		t.Fatal("resolver failure reported as a bad credential")
	}
}

func TestNativePrefixNeverSelectsAnAIConnection(t *testing.T) {
	grant, r := authorized(t)
	raw := account.AppTokenPrefix + core.RandomToken()
	// A matching row must never override the token's transport boundary.
	grant.digest = sha256.Sum256([]byte(raw))
	r.Header.Set("Authorization", "Bearer "+raw)
	actor, err := NewAccess(grant).Authenticate(r)
	if e, ok := errors.AsType[*core.Error](err); !ok || e.Code != core.Unauthenticated || actor.Connection != nil {
		t.Fatal("a native credential reached the AI resolver")
	}
}

func TestRollingLimitIsPerConnectionSurvivesRotationAndResetsAtOneMinute(t *testing.T) {
	g, r := authorized(t)
	now := time.Now()
	a := NewAccess(g)
	a.now = func() time.Time { return now }
	var successes, limited atomic.Int32
	var wg sync.WaitGroup
	for range 130 {
		wg.Go(func() {
			_, err := a.Authenticate(r)
			if err == nil {
				successes.Add(1)
			} else if cause, ok := errors.AsType[*core.Error](err); ok && cause.Code == core.RateLimited {
				limited.Add(1)
			}
		})
	}
	wg.Wait()
	if successes.Load() != 120 || limited.Load() != 10 {
		t.Fatal("unexpected one-minute quota")
	}
	next := rand.Text()
	g.digest = sha256.Sum256([]byte(next))
	r.Header.Set("Authorization", "Bearer "+next)
	now = now.Add(time.Minute - time.Nanosecond)
	if _, err := a.Authenticate(r); err == nil {
		t.Fatal("token rotation reset the quota")
	}
	if !a.allow(core.NewID()) {
		t.Fatal("connection quotas shared")
	}
	now = now.Add(time.Nanosecond)
	if _, err := a.Authenticate(r); err != nil {
		t.Fatal("expired window still counted")
	}
}

func TestQuotaMemoryCapReleasesOnlyIdleConnections(t *testing.T) {
	now := time.Now()
	a := NewAccess(nil)
	a.now = func() time.Time { return now }
	for range maxActiveConnections {
		if !a.allow(core.NewID()) {
			t.Fatal("reached cap early")
		}
	}
	if a.allow(core.NewID()) {
		t.Fatal("unbounded quota storage")
	}
	now = now.Add(time.Minute)
	if !a.allow(core.NewID()) || len(a.windows) != 1 {
		t.Fatal("idle connections not released")
	}
}
