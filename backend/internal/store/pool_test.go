package store

import (
	"strings"
	"testing"
	"time"
)

const testURL = "postgres://tp@127.0.0.1:1/example?sslmode=disable"

func TestOpenLazyBoundedPool(t *testing.T) {
	const overrides = "&pool_max_conns=80&pool_min_conns=2&pool_min_idle_conns=1" +
		"&pool_max_conn_lifetime=0s&pool_max_conn_lifetime_jitter=1h&pool_max_conn_idle_time=0s" +
		"&pool_health_check_period=2s&connect_timeout=90"
	pool, err := Open(t.Context(), testURL+overrides)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	cfg := pool.Config()
	if cfg.MaxConns != 10 || cfg.MinConns != 0 || cfg.MinIdleConns != 0 || pool.Stat().NewConnsCount() != 0 {
		t.Errorf("max=%d min=%d minIdle=%d opened=%d, want 10/0/0/0",
			cfg.MaxConns, cfg.MinConns, cfg.MinIdleConns, pool.Stat().NewConnsCount())
	}
	if cfg.MaxConnLifetime != 30*time.Minute || cfg.MaxConnLifetimeJitter != 0 ||
		cfg.MaxConnIdleTime != 5*time.Minute || cfg.HealthCheckPeriod != time.Minute ||
		cfg.ConnConfig.ConnectTimeout != 5*time.Second {
		t.Errorf("lifetime=%v jitter=%v idle=%v health=%v connect=%v",
			cfg.MaxConnLifetime, cfg.MaxConnLifetimeJitter, cfg.MaxConnIdleTime,
			cfg.HealthCheckPeriod, cfg.ConnConfig.ConnectTimeout)
	}
}

func TestOpenRejectsMissingOrMalformedConfigurationWithoutEchoingURL(t *testing.T) {
	for _, url := range []string{"   ", strings.Replace(testURL, ":1/", ":invalid/", 1)} {
		pool, err := Open(t.Context(), url)
		if pool != nil {
			pool.Close()
			t.Fatal("invalid configuration created a pool")
		}
		requireStep(t, err, "parse database configuration", "", 0)
	}
}
