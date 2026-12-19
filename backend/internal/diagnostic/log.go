package diagnostic

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/url"
	"regexp"
	"strings"
	"syscall"

	"github.com/jackc/pgx/v5/pgconn"
)

// New creates the process logger. Error strings, request targets and user
// content must never be logged. Redaction here is a last line of defense.
func New(w io.Writer, level slog.Level, dsn, sessionSecret string) *slog.Logger {
	secrets := []string{dsn, sessionSecret}
	if u, err := url.Parse(dsn); err == nil {
		if password, ok := u.User.Password(); ok {
			secrets = append(secrets, password)
		}
		// pgx also accepts credentials as URL parameters.
		query := u.Query()
		secrets = append(secrets, query["password"]...)
		secrets = append(secrets, query["sslpassword"]...)
	}
	opts := &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			// The database message is the sole free-form log value. A short
			// password must never change IDs or other server-generated metadata.
			if a.Key != "db_message" || a.Value.Kind() != slog.KindString {
				return a
			}
			s := a.Value.String()
			for _, secret := range secrets {
				if secret != "" && strings.Contains(s, secret) {
					s = strings.ReplaceAll(s, secret, "[redacted]")
				}
			}
			return slog.String(a.Key, s)
		},
	}
	return slog.New(slog.NewJSONHandler(w, opts))
}

// Failure only inspects typed causes. pgx and net error strings can contain
// credentials, SQL, query arguments or host names.
func Failure(logger *slog.Logger, operation string, err error) {
	logger = logger.With("operation", operation)
	var step *StepError
	if errors.As(err, &step) {
		logger = logger.With("step", step.Step)
		if step.Migration != "" {
			logger = logger.With("migration", step.Migration)
		}
		if step.Version != 0 {
			logger = logger.With("version", step.Version)
		}
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		logger.Error("database error", "sqlstate", pg.Code, "db_message", pgMessage(pg.Message),
			"position", pg.Position)
		return
	}
	logger.Error("operation failed", "reason", reason(err))
}

var (
	sensitive = regexp.MustCompile(`(?i)(://|password\s*[:=]|secret|authorization|bearer|token|cookie|session|[\r\n])`)
	quoted    = regexp.MustCompile(`"[^"]*"|'[^']*'`)
)

// Keep PostgreSQL's primary message, never Detail, Where or InternalQuery.
// Redact literals and identifiers which may originate in user data.
func pgMessage(s string) string {
	if sensitive.MatchString(s) || len(s) > 512 {
		return "sensitive database diagnostic omitted"
	}
	return quoted.ReplaceAllString(s, "[redacted]")
}

func reason(err error) string {
	var dns *net.DNSError
	var connect *pgconn.ConnectError
	var parse *pgconn.ParseConfigError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline exceeded"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection refused"
	case errors.Is(err, syscall.EADDRINUSE):
		return "address already in use"
	case errors.Is(err, syscall.EACCES):
		return "permission denied"
	case errors.Is(err, syscall.ENOENT):
		return "file not found"
	case errors.As(err, &dns):
		return "host lookup failed"
	case errors.As(err, &parse):
		return "invalid database configuration"
	case errors.As(err, &connect):
		return "database connection failed"
	default:
		return "unexpected failure"
	}
}
