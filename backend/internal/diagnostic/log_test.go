package diagnostic

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/url"
	"reflect"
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

func failureFields(t *testing.T, operation string, err error, private string) map[string]any {
	t.Helper()
	var out bytes.Buffer
	Failure(New(&out, slog.LevelInfo, "", ""), operation, err)
	if private != "" && strings.Contains(out.String(), private) {
		t.Fatal("private value in failure log")
	}
	var fields map[string]any
	if decodeErr := json.Unmarshal(out.Bytes(), &fields); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	return fields
}

func TestFailureClassifiesFilesystemCauses(t *testing.T) {
	private := rand.Text()
	for _, tc := range []struct {
		cause error
		want  string
	}{
		{fs.ErrNotExist, "file not found"},
		{fs.ErrInvalid, "invalid argument"},
		{syscall.ENOENT, "file not found"},
		{fs.ErrPermission, "permission denied"},
		{syscall.EACCES, "permission denied"},
		{fs.ErrExist, "file already exists"},
		{io.ErrUnexpectedEOF, "unexpected end of file"},
	} {
		t.Run(fmt.Sprintf("%s/%T", tc.want, tc.cause), func(t *testing.T) {
			wrapped := fmt.Errorf("%s: %w", private, &fs.PathError{Path: private, Err: tc.cause})
			for _, err := range []error{tc.cause, wrapped, errors.Join(&privateCause{value: private}, wrapped)} {
				got := failureFields(t, "configure HTTP server", err, private)
				if got["reason"] != tc.want || got["error_type"] != fmt.Sprintf("%T", tc.cause) {
					t.Errorf("%T: reason = %v, type = %v, want %q and %T", err, got["reason"], got["error_type"], tc.want, tc.cause)
				}
			}
		})
	}
}

type privateCause struct {
	value  string
	called bool
}

func (e *privateCause) Error() string {
	e.called = true
	return e.value
}

func TestFailureLogsNestedStepsAndLeafTypeWithoutFormattingCause(t *testing.T) {
	cause := &privateCause{value: rand.Text()}
	inner := &StepError{Step: "read migration", Migration: "0002_second.up.sql", Version: 2,
		Err: &fs.PathError{Path: cause.value, Err: cause}}
	middle := &StepError{Step: "apply version", Err: fmt.Errorf("%s: %w", cause.value, inner)}
	outer := &StepError{Step: "run migrations", Err: middle}
	got := failureFields(t, "migrate up", errors.Join(outer, errors.New(cause.value)), cause.value)
	if cause.called {
		t.Error("formatted private cause")
	}
	for key, want := range map[string]any{
		"step": "run migrations", "steps": []any{"run migrations", "apply version", "read migration"},
		"migration": "0002_second.up.sql", "version": float64(2),
		"reason": "unexpected failure", "error_type": "*diagnostic.privateCause",
	} {
		if !reflect.DeepEqual(got[key], want) {
			t.Errorf("%s = %v, want %v", key, got[key], want)
		}
	}
}

func TestFailureLogsJoinedDatabaseCauseWithItsOwnStepsAndNoUnknownPosition(t *testing.T) {
	const message = `column "key_hash" of relation "tp_idempotency_keys" does not exist`
	pg := &pgconn.PgError{Code: "42703", Message: message, Detail: rand.Text()}
	apply := &StepError{Step: "execute migration", Migration: "0001_infrastructure.down.sql", Version: 1, Err: pg}
	other := &StepError{Step: "other", Migration: "0002_second.down.sql", Version: 2, Err: fs.ErrInvalid}
	err := &StepError{Step: "run migrations", Err: errors.Join(other, fmt.Errorf("apply: %w", apply))}
	got := failureFields(t, "migrate down", err, pg.Detail)
	for key, want := range map[string]any{
		"step": "run migrations", "steps": []any{"run migrations", "execute migration"},
		"migration": "0001_infrastructure.down.sql", "version": float64(1),
		"sqlstate": "42703", "db_message": message,
	} {
		if !reflect.DeepEqual(got[key], want) {
			t.Errorf("%s = %v, want %v", key, got[key], want)
		}
	}
	if _, exists := got["position"]; exists {
		t.Error("position logged without a database offset")
	}
}

func TestDatabaseDiagnosticOnlyPreservesMigrationIdentifiers(t *testing.T) {
	private := fmt.Sprintf("%x", rand.Text())
	for _, tc := range []struct {
		name, operation, code, message, want string
	}{
		{"table", "migrate up", "42P01", `relation "tp_missing" does not exist`, `relation "tp_missing" does not exist`},
		{"session table", "migrate up", "42P01", `relation "tp_sessions" does not exist`, `relation "tp_sessions" does not exist`},
		{"credential outside name", "migrate up", "42P01", `relation "tp_sessions" password=` + private, "sensitive database diagnostic omitted"},
		{"business", "handle request", "42P01", `relation "tp_` + private + `" does not exist`, "relation [redacted] does not exist"},
		{"literal", "migrate up", "23514", `constraint "tp_guard" rejected '` + private + `'`, `constraint "tp_guard" rejected [redacted]`},
		{"nested quotes", "migrate up", "23514", `rejected 'relation "tp_` + private + `"''s value'`, "rejected [redacted]"},
		{"input", "migrate up", "22P02", `invalid input syntax for type integer: "` + private + `"`, "invalid input syntax for type integer: [redacted]"},
		{"connection", "migrate up", "08006", `relation "postgres://` + private + `"`, "sensitive database diagnostic omitted"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pg := &pgconn.PgError{Code: tc.code, Message: tc.message}
			got := failureFields(t, tc.operation, pg, private)
			if got["db_message"] != tc.want || got["sqlstate"] != tc.code {
				t.Errorf("message = %v, state = %v, want %q and %q", got["db_message"], got["sqlstate"], tc.want, tc.code)
			}
		})
	}
}

func TestJoinedBusinessFailureDoesNotInheritMigrationContext(t *testing.T) {
	private := fmt.Sprintf("%x", rand.Text())
	other := &StepError{Step: "read migration", Migration: "0001_infrastructure.up.sql", Version: 1, Err: fs.ErrNotExist}
	pg := &pgconn.PgError{Code: "42P01", Message: `relation "tp_` + private + `" does not exist`}
	got := failureFields(t, "handle request", errors.Join(other, &StepError{Step: "load", Err: pg}), private)
	if got["step"] != "load" || got["db_message"] != "relation [redacted] does not exist" {
		t.Error("database error did not retain the business step and redacted message")
	}
	for _, key := range []string{"steps", "migration", "version"} {
		if _, exists := got[key]; exists {
			t.Errorf("unexpected field %s", key)
		}
	}
}

func TestModuleDatabaseFailureOmitsCustomMessageAndMalformedSQLState(t *testing.T) {
	private := rand.Text()
	for _, tt := range []struct{ code, want string }{
		{"P0001", "P0001"},
		{private, "unknown"},
	} {
		pg := &pgconn.PgError{Code: tt.code, Message: private}
		got := failureFields(t, "handle request", At("changes", "save", pg), private)
		if got["module"] != "changes" || got["step"] != "save" ||
			got["sqlstate"] != tt.want || got["db_message"] != "database error" {
			t.Error("missing safe fallback for custom PostgreSQL failure")
		}
	}
}

func TestMigrationIdentifiersStillRedactConfiguredCredentials(t *testing.T) {
	password, session := fmt.Sprintf("%x", rand.Text()), fmt.Sprintf("%x", rand.Text())
	dsn := "postgres://" + url.UserPassword("example", password).String() + "@localhost/travelpaper"
	pg := &pgconn.PgError{Code: "42703", Message: `column "c_` + session + `" of relation "tp_` + password + `" does not exist`}
	var out bytes.Buffer
	Failure(New(&out, slog.LevelInfo, dsn, session), "apply", &StepError{
		Step: "execute migration", Migration: "0001_infrastructure.up.sql", Err: pg,
	})
	var fields map[string]any
	if err := json.Unmarshal(out.Bytes(), &fields); err != nil {
		t.Fatal(err)
	}
	if fields["db_message"] != `column "c_[redacted]" of relation "tp_[redacted]" does not exist` ||
		strings.Contains(out.String(), password) || strings.Contains(out.String(), session) {
		t.Error("configured credentials not redacted within migration identifiers")
	}
}
