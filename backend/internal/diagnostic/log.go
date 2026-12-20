package diagnostic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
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
func New(w io.Writer, level slog.Level, dsn, sessionSecret string, extra ...string) *slog.Logger {
	secrets := append([]string{dsn, sessionSecret}, extra...)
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
	pg, _ := errors.AsType[*pgconn.PgError](err)
	var trace stepContext
	var cause error
	for current := err; current != nil; current = nextCause(current, pg) {
		cause = current
		if step, ok := current.(interface{ recordStep(*stepContext) }); ok {
			step.recordStep(&trace)
		}
	}
	if trace.module != "" {
		logger = logger.With("module", trace.module)
		if len(trace.steps) > 1 {
			logger = logger.With("modules", trace.modules)
		}
	}
	if len(trace.steps) > 0 {
		logger = logger.With("step", trace.steps[0])
	}
	if len(trace.steps) > 1 {
		logger = logger.With("steps", trace.steps)
	}
	if trace.migration != "" {
		logger = logger.With("migration", trace.migration)
	}
	if trace.version != 0 {
		logger = logger.With("version", trace.version)
	}
	if pg != nil {
		if pg.Position > 0 {
			logger = logger.With("position", pg.Position)
		}
		state, message := databaseDiagnostic(pg, trace, operation)
		logger.Error("database error", "sqlstate", state, "db_message", message)
		return
	}
	logger.Error("operation failed", "reason", reason(err), "error_type", fmt.Sprintf("%T", cause))
}

// Business queries may trigger arbitrary PostgreSQL messages, including
// unquoted user data. Describe the state without reading the message.
func databaseDiagnostic(pg *pgconn.PgError, trace stepContext, operation string) (string, string) {
	if !sqlState.MatchString(pg.Code) {
		return "unknown", "database error"
	}
	if trace.module == "" {
		migrating := trace.migration != "" || operation == "migrate up" || operation == "migrate down"
		return pg.Code, pgMessage(pg.Message, migrating)
	}
	if message, ok := databaseReasons[pg.Code]; ok {
		return pg.Code, message
	}
	return pg.Code, "database error"
}

var sqlState = regexp.MustCompile(`^[0-9A-Z]{5}$`)

var databaseReasons = map[string]string{
	"08006": "connection failure",
	"22012": "division by zero",
	"22P02": "invalid text representation",
	"23502": "not null violation",
	"23503": "foreign key violation",
	"23505": "unique violation",
	"23514": "check violation",
	"40001": "serialization failure",
	"40P01": "deadlock detected",
	"42501": "insufficient privilege",
	"42601": "syntax error",
	"42703": "undefined column",
	"42P01": "undefined table",
	"55P03": "lock not available",
	"57014": "query canceled",
}

// For joined errors, keep steps and type on the branch that supplied the
// database error or the classified reason. Ties follow errors.Join order.
func nextCause(err error, pg *pgconn.PgError) error {
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		return errors.Unwrap(err)
	}
	want := reason(err)
	for _, child := range joined.Unwrap() {
		if pg != nil && errors.Is(child, pg) || pg == nil && reason(child) == want {
			return child
		}
	}
	return nil
}

var (
	sensitive       = regexp.MustCompile(`(?i)(://|password\s*[:=]|secret|authorization|bearer|token|cookie|session|[\r\n])`)
	quoted          = regexp.MustCompile(`"(?:""|[^"])*"|'(?:''|[^'])*'`)
	migrationName   = regexp.MustCompile(`(?i)\b(?:relation|table|column|constraint|index|schema|sequence|view|type|function) "[a-z_][a-z0-9_$.]*"`)
	migrationQuoted = regexp.MustCompile(migrationName.String() + "|" + quoted.String())
)

func sensitiveMessage(s string, migrating bool) bool {
	if migrating {
		// A table named tp_sessions is safe. Configured secrets are still
		// removed from the complete db_message by the logger.
		s = migrationName.ReplaceAllString(s, "")
	}
	return sensitive.MatchString(s)
}

// Keep PostgreSQL's primary message, never Detail, Where or InternalQuery.
// Only embedded migrations may expose simple names in object positions.
// A quoted syntax error token or invalid input can still contain private data.
func pgMessage(s string, migrating bool) string {
	if len(s) > 512 || sensitiveMessage(s, migrating) {
		return "sensitive database diagnostic omitted"
	}
	if !migrating {
		return quoted.ReplaceAllString(s, "[redacted]")
	}
	return migrationQuoted.ReplaceAllStringFunc(s, func(match string) string {
		if match[0] == '"' || match[0] == '\'' {
			return "[redacted]"
		}
		return match
	})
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
	case errors.Is(err, fs.ErrPermission):
		return "permission denied"
	case errors.Is(err, fs.ErrExist):
		return "file already exists"
	case errors.Is(err, fs.ErrNotExist):
		return "file not found"
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "unexpected end of file"
	case errors.Is(err, fs.ErrInvalid):
		return "invalid argument"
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
