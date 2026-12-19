package diagnostic

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"syscall"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestDatabaseDiagnosticKeepsStepSQLStateAndMessagePrivateValuesOut(t *testing.T) {
	password, session, data := rand.Text(), rand.Text(), rand.Text()
	dsn := "postgres://" + url.UserPassword("example", password).String() + "@localhost/travelpaper"
	pg := &pgconn.PgError{
		Code: "42601", Message: `syntax error at or near "` + data + `"`,
		Detail: dsn, Hint: session, Position: 8, InternalQuery: "SELECT " + data,
	}
	var out bytes.Buffer
	logger := New(&out, slog.LevelInfo, dsn, session)
	Failure(logger, "migrate up", &StepError{
		Step: "apply", Migration: "0001_infrastructure.up.sql",
		Err: fmt.Errorf("%s: %w", dsn, pg),
	})
	var line map[string]any
	if err := json.Unmarshal(out.Bytes(), &line); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{
		"operation": "migrate up", "step": "apply", "migration": "0001_infrastructure.up.sql",
		"sqlstate": "42601", "db_message": "syntax error at or near [redacted]", "position": float64(8),
	} {
		if line[key] != want {
			t.Errorf("%s = %v, want %v", key, line[key], want)
		}
	}
	Failure(logger, "ping", errors.New(dsn))
	Failure(logger, "ping", &pgconn.PgError{Code: "08006", Message: "failed to connect to " + dsn})
	Failure(logger, "ping", &pgconn.PgError{Code: "08006", Message: session + " " + password})
	for _, private := range []string{dsn, "postgres://", password, session, data} {
		if strings.Contains(out.String(), private) {
			t.Error("private value in log")
		}
	}
}

func TestConnectionAndHistoryDiagnostics(t *testing.T) {
	var out bytes.Buffer
	logger := New(&out, slog.LevelInfo, "", "")
	Failure(logger, "ping", fmt.Errorf("private: %w", syscall.ECONNREFUSED))
	if !strings.Contains(out.String(), `"reason":"connection refused"`) || strings.Contains(out.String(), "private") {
		t.Fatalf("unexpected connection diagnostic: %s", out.String())
	}
	out.Reset()
	Failure(logger, "migrate down", &StepError{Step: "unknown migration version", Version: 9})
	if !strings.Contains(out.String(), `"version":9`) || !strings.Contains(out.String(), `"step":"unknown migration version"`) {
		t.Fatalf("unexpected history diagnostic: %s", out.String())
	}
}

func TestDatabaseURLQueryPasswordIsRedacted(t *testing.T) {
	password := rand.Text()
	var out bytes.Buffer
	dsn := "postgres://localhost/travelpaper?password=" + url.QueryEscape(password)
	logger := New(&out, slog.LevelInfo, dsn, "")
	Failure(logger, "ping", &pgconn.PgError{Code: "08006", Message: "connection failed for " + password})
	var entry struct {
		Message string `json:"db_message"`
	}
	if err := json.Unmarshal(out.Bytes(), &entry); err != nil {
		t.Fatal(err)
	}
	if entry.Message != "connection failed for [redacted]" || strings.Contains(out.String(), password) {
		t.Fatal("password from a URL query was not removed from the diagnostic")
	}
}

func TestLoggerRespectsMinimumLevel(t *testing.T) {
	var out bytes.Buffer
	logger := New(&out, slog.LevelWarn, "", "")
	logger.Info("filtered")
	logger.Warn("visible")
	if strings.Contains(out.String(), "filtered") || !strings.Contains(out.String(), "visible") {
		t.Fatalf("level filter failed: %s", out.String())
	}
}
