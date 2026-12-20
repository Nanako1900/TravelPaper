package config

import (
	"crypto/rand"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func validEnv() map[string]string {
	return map[string]string{
		"ENVIRONMENT":    "development",
		"AUTH_MODE":      "dev",
		"SESSION_SECRET": strings.Repeat("x", 32),
		"LISTEN_ADDR":    "127.0.0.1:8080",
		"DATABASE_URL":   "postgres://" + url.UserPassword("test", rand.Text()).String() + "@localhost/travelpaper",
		"LOG_LEVEL":      "info",
	}
}

func load(env map[string]string) (Config, error) {
	return Load(func(key string) string { return env[key] })
}

func TestInvalidSettingsRejectOneChange(t *testing.T) {
	const (
		envError  = "ENVIRONMENT must be development, test or production"
		modeError = "AUTH_MODE must be dev or nanako"
		keyError  = "SESSION_SECRET must contain 32 to 1024 bytes"
		addrError = "LISTEN_ADDR must specify host and port 1 to 65535"
		devError  = "AUTH_MODE=dev requires a loopback IP in LISTEN_ADDR"
		dbError   = "DATABASE_URL must be a PostgreSQL URL with host and database"
	)
	for _, tt := range []struct{ name, key, value, want string }{
		{"missing auth", "AUTH_MODE", "", modeError},
		{"unknown auth", "AUTH_MODE", "fake", modeError},
		{"missing environment", "ENVIRONMENT", "", envError},
		{"misspelled production", "ENVIRONMENT", "prod", envError},
		{"production dev", "ENVIRONMENT", "production", "AUTH_MODE=dev is forbidden in production"},
		{"missing secret", "SESSION_SECRET", "", keyError},
		{"short secret", "SESSION_SECRET", strings.Repeat("x", 31), keyError},
		{"blank secret", "SESSION_SECRET", strings.Repeat(" ", 32), keyError},
		{"long secret", "SESSION_SECRET", strings.Repeat("x", 1025), keyError},
		{"invalid proxy list", "TRUSTED_PROXIES", "192.0.2.1,invalid", "TRUSTED_PROXIES must list trusted IPs or network prefixes separated by commas"},
		{"unknown log level", "LOG_LEVEL", "trace", "LOG_LEVEL must be debug, info, warn or error"},
		{"all interfaces", "LISTEN_ADDR", ":8080", devError},
		{"public IPv4", "LISTEN_ADDR", "0.0.0.0:8080", devError},
		{"public IPv6", "LISTEN_ADDR", "[::]:8080", devError},
		{"untrusted DNS", "LISTEN_ADDR", "localhost.example:8080", devError},
		{"missing port", "LISTEN_ADDR", "127.0.0.1", addrError},
		{"invalid port", "LISTEN_ADDR", "127.0.0.1:65536", addrError},
		{"zero port", "LISTEN_ADDR", "127.0.0.1:0", addrError},
		{"missing database", "DATABASE_URL", "", dbError},
		{"bad DSN", "DATABASE_URL", "postgres://db/travelpaper%2", dbError},
		{"missing database name", "DATABASE_URL", "postgres://db/", dbError},
		{"missing database host", "DATABASE_URL", "postgres:///travelpaper", dbError},
		{"wrong scheme", "DATABASE_URL", "https://db/travelpaper", dbError},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := validEnv()
			env[tt.key] = tt.value
			got, err := load(env)
			if err == nil || err.Error() != tt.want || got != (Config{}) {
				t.Errorf("got error %v, want %q and an empty config", err, tt.want)
			}
		})
	}
}

func TestTrustForwardedSourcesOnlyFromConfiguredProxies(t *testing.T) {
	req := httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)
	req.RemoteAddr = "192.0.2.4:9000"
	req.Header.Set("X-Forwarded-For", "203.0.113.3")
	for list, want := range map[string]string{"": "192.0.2.4", "192.0.2.5": "192.0.2.4", "192.0.2.2,192.0.2.4/31": "203.0.113.3"} {
		env := validEnv()
		env["TRUSTED_PROXIES"] = list
		c, err := load(env)
		if err != nil || c.TrustedProxies.Source(req).String() != want {
			t.Errorf("unexpected source for proxy list %q", list)
		}
	}
}

func TestTunnelSourceNeedsBothTraefikAndCloudflared(t *testing.T) {
	req := httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)
	req.RemoteAddr = "192.0.2.4:9000"
	// The visitor supplied a forged leftmost entry. Cloudflare appended
	// the visitor, then Traefik appended its direct peer (cloudflared).
	req.Header.Set("X-Forwarded-For", "203.0.113.99, 203.0.113.3, 198.51.100.9")
	for list, want := range map[string]string{
		"":                             "192.0.2.4",
		"198.51.100.8/29":              "192.0.2.4",
		"192.0.2.0/29":                 "198.51.100.9",
		"192.0.2.0/29,198.51.100.8/29": "203.0.113.3",
	} {
		env := validEnv()
		env["TRUSTED_PROXIES"] = list
		c, err := load(env)
		if err != nil {
			t.Fatal(err)
		}
		if got := c.TrustedProxies.Source(req).String(); got != want {
			t.Errorf("proxy list %q yielded %s, want %s", list, got, want)
		}
	}
}

func TestAllowedSettings(t *testing.T) {
	for _, tt := range []struct{ env, auth, addr, want string }{
		{"development", "dev", "", "127.0.0.1:8080"},
		{"development", "dev", "[::1]:80", "[::1]:80"},
		{"test", "dev", "127.0.0.2:1234", "127.0.0.2:1234"},
		{"production", "nanako", "0.0.0.0:8080", "0.0.0.0:8080"},
	} {
		env := validEnv()
		env["ENVIRONMENT"], env["AUTH_MODE"], env["LISTEN_ADDR"] = tt.env, tt.auth, tt.addr
		if tt.auth == "nanako" {
			env["PUBLIC_URL"] = "https://example.org"
			env["NANAKO_CLIENT_ID"], env["NANAKO_CLIENT_SECRET"] = rand.Text(), rand.Text()
		}
		env["STATIC_DIR"] = "dist"
		c, err := load(env)
		if err != nil || c.ListenAddr != tt.want || c.StaticDir != "dist" ||
			c.AuthMode != tt.auth || c.Environment != tt.env || c.SessionSecret != env["SESSION_SECRET"] ||
			c.DatabaseURL != env["DATABASE_URL"] {
			t.Errorf("failed to load %s %s %s: %v", tt.env, tt.auth, tt.addr, err)
		}
	}
}

func TestLogLevels(t *testing.T) {
	for input, want := range map[string]slog.Level{
		"": slog.LevelInfo, "info": slog.LevelInfo, "debug": slog.LevelDebug,
		"warn": slog.LevelWarn, "error": slog.LevelError,
	} {
		env := validEnv()
		env["LOG_LEVEL"] = input
		c, err := load(env)
		if err != nil || c.LogLevel != want {
			t.Errorf("LOG_LEVEL=%q gave %v, %v, want %v", input, c.LogLevel, err, want)
		}
	}
}
