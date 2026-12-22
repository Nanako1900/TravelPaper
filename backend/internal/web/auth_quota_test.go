package web

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/clientip"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/identity"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

type loginCounter struct {
	account.Store
	account.Provider
	account.AppCodes
	web, app int
}

func (*loginCounter) Start(string, string) (string, error) {
	return "https://example.org/authorize", nil
}

func (c *loginCounter) Begin(_ context.Context, a account.Attempt) error {
	if a.App == nil {
		c.web++
	} else {
		c.app++
	}
	return nil
}

func TestWebAndNativeLoginShareOneSourceLimitBeforeSavingState(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const uri = "org.example.app:/login/callback"
		store := new(loginCounter)
		proxies, err := clientip.Parse("192.0.2.1")
		if err != nil {
			t.Fatal(err)
		}
		api := API{Login: identity.Flow{Store: store, Provider: store, AppCodes: store, AppRedirects: []string{uri}}, TrustedProxies: proxies}
		srv, err := server.New("", "", slog.New(slog.NewTextHandler(io.Discard, nil)), nil, api.sessionRoutes)
		if err != nil {
			t.Fatal(err)
		}
		app := "?" + url.Values{"client": {"ios"}, "redirect_uri": {uri}, "code_challenge_method": {"S256"}, "code_challenge": {core.RandomToken()}, "state": {core.RandomToken()}}.Encode()
		call := func(query, forwarded string, want int) {
			t.Helper()
			r := httptest.NewRequestWithContext(t.Context(), "GET", "/auth/login"+query, nil)
			r.RemoteAddr = "192.0.2.1:9000"
			r.Header.Set("X-Forwarded-For", forwarded)
			w := httptest.NewRecorder()
			srv.Handler.ServeHTTP(w, r)
			if w.Code != want {
				t.Fatalf("login status %d, want %d", w.Code, want)
			}
			if want == 429 && (w.Header().Get("Location") != "" || w.Header().Get("Set-Cookie") != "" ||
				!strings.Contains(w.Body.String(), `"code":"rate_limited"`)) {
				t.Fatal("throttled login redirected, issued a cookie or omitted error code")
			}
		}
		const peer = "198.51.100.1"
		for range 30 {
			call("", peer, 302)
			call(app, peer, 302)
		}
		call("", peer, 429)
		call(app, "203.0.113.1, "+peer, 429)
		call(app, "198.51.100.2", 302)
		time.Sleep(time.Second)
		call("", peer, 302)
		call(app, peer, 429)
		if store.web != 31 || store.app != 31 {
			t.Fatalf("saved %d web and %d app states", store.web, store.app)
		}
	})
}
