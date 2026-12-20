//go:build integration

package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestSeedCLIReusesAccountsCreatesNoCookiesAndRecordsEveryVersion(t *testing.T) {
	dsn, pool := migrationDatabase(t)
	migrationLog(t, dsn, "up", 0)
	env := map[string]string{"AUTH_MODE": "dev", "ENVIRONMENT": "test", "SESSION_SECRET": rand.Text() + rand.Text(), "DATABASE_URL": dsn}
	for _, created := range []bool{true, false} {
		var out bytes.Buffer
		code := run(t.Context(), []string{"seed"}, func(k string) string { return env[k] }, &out)
		var report struct {
			Msg     string
			Created *bool
		}
		if code != 0 || json.Unmarshal(out.Bytes(), &report) != nil || report.Msg != "seed complete" || report.Created == nil || *report.Created != created {
			t.Fatalf("unexpected seed result, status %d", code)
		}
		for _, secret := range []string{"阿树", "小禾", "团团", "星原", "雾川", "示例之旅", env["SESSION_SECRET"], dsn} {
			if strings.Contains(out.String(), secret) {
				t.Error("private seed data logged")
			}
		}
	}
	for table, n := range map[string]int{"tp_users": 2, "tp_sessions": 0, "tp_books": 1, "tp_members": 3, "tp_days": 5, "tp_items": 20, "tp_bookings": 5, "tp_legs": 5, "tp_expenses": 11, "tp_rates": 1, "tp_transfers": 1} {
		var got int
		testdb.Require(t, pool.QueryRow(t.Context(), "SELECT count(*) FROM "+table).Scan(&got))
		if got != n {
			t.Errorf("%s has %d rows want %d", table, got, n)
		}
	}
	var submitted, versions int
	testdb.Require(t, pool.QueryRow(t.Context(), "SELECT (SELECT count(*) FROM tp_operations),sum(version) FROM tp_entities").Scan(&submitted, &versions))
	if submitted != versions || submitted < 40 {
		t.Fatalf("operations %d total versions %d", submitted, versions)
	}
}
