package store

import (
	"context"
	"io/fs"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/migrations"
)

const migrationLock int64 = 0x54504d4947524154 // "TPMIGRAT", scoped to this database.

const createHistory = `CREATE TABLE IF NOT EXISTS tp_schema_migrations (
    version bigint PRIMARY KEY CHECK (version > 0),
    name text NOT NULL,
    applied_at timestamptz NOT NULL DEFAULT now()
)`

var migrationFilename = regexp.MustCompile(`^[0-9]{4}_[a-z][a-z0-9_]*\.(up|down)\.sql$`)

type migration struct {
	version int64
	name    string
}

// Migrate applies all pending versions ("up") or rolls back the latest ("down").
// The entire invocation, including schema history, is a single transaction.
func Migrate(ctx context.Context, pool *pgxpool.Pool, direction string) error {
	_, err := MigrateVersions(ctx, pool, direction)
	return err
}

// MigrateVersions returns the versions committed by this invocation, in
// execution order. An empty slice means no work. Errors return no versions.
func MigrateVersions(ctx context.Context, pool *pgxpool.Pool, direction string) ([]int64, error) {
	return runMigrations(ctx, pool, direction, migrations.Files)
}

func runMigrations(ctx context.Context, pool *pgxpool.Pool, direction string, files fs.FS) ([]int64, error) {
	if direction != "up" && direction != "down" {
		return nil, &diagnostic.StepError{Step: "invalid migration direction", Err: fs.ErrInvalid}
	}
	chain, err := migrationChain(files)
	if err != nil {
		return nil, err
	}
	// A waiter must see the preceding transaction's commit after taking the lock.
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return nil, &diagnostic.StepError{Step: "begin migration transaction", Err: err}
	}
	defer func() { _ = tx.Rollback(ctx) }() // pgx releases the connection on commit or rollback.
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", migrationLock); err != nil {
		return nil, &diagnostic.StepError{Step: "lock migrations", Err: err}
	}
	if _, err = tx.Exec(ctx, createHistory); err != nil {
		return nil, &diagnostic.StepError{Step: "create migration history", Err: err}
	}
	count, err := appliedCount(ctx, tx, chain)
	if err != nil {
		return nil, err
	}
	pending := chain[count:]
	if direction == "down" {
		pending = chain[max(0, count-1):count]
	}
	for _, m := range pending {
		if err := m.apply(ctx, tx, direction, files); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, &diagnostic.StepError{Step: "commit migrations", Err: err}
	}
	versions := make([]int64, len(pending))
	for i, m := range pending {
		versions[i] = m.version
	}
	return versions, nil
}

func migrationChain(files fs.FS) ([]migration, error) {
	names, err := fs.Glob(files, "*.sql")
	if err != nil {
		return nil, &diagnostic.StepError{Step: "list migrations", Err: err}
	}
	if len(names) == 0 {
		return nil, &diagnostic.StepError{Step: "missing migration files", Err: fs.ErrNotExist}
	}
	// Four-digit numbers sort lexically. Each down file must be followed by
	// the matching up file, with no duplicate numbers or gaps.
	chain := make([]migration, 0, len(names)/2)
	for i := 0; i < len(names); i += 2 {
		file := names[i]
		if !migrationFilename.MatchString(file) {
			return nil, &diagnostic.StepError{Step: "invalid migration filename", Err: fs.ErrInvalid}
		}
		name, _, _ := strings.Cut(file, ".")
		version, _ := strconv.ParseInt(name[:4], 10, 64) // Four digits validated above.
		if file != name+".down.sql" || i+1 >= len(names) || names[i+1] != name+".up.sql" {
			return nil, &diagnostic.StepError{Step: "missing migration pair", Migration: file, Version: version, Err: fs.ErrNotExist}
		}
		if version != int64(len(chain)+1) {
			return nil, &diagnostic.StepError{Step: "invalid migration sequence", Migration: file, Version: version, Err: fs.ErrInvalid}
		}
		chain = append(chain, migration{version: version, name: name})
	}
	return chain, nil
}

// Only a prefix of the embedded chain is a valid migration history.
func appliedCount(ctx context.Context, tx pgx.Tx, chain []migration) (int, error) {
	rows, err := tx.Query(ctx, "SELECT version, name FROM tp_schema_migrations ORDER BY version")
	if err != nil {
		return 0, &diagnostic.StepError{Step: "read migration history", Err: err}
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var version int64
		var name string
		if err := rows.Scan(&version, &name); err != nil {
			return 0, &diagnostic.StepError{Step: "scan migration history", Err: err}
		}
		if version < 1 || version > int64(len(chain)) {
			return 0, &diagnostic.StepError{Step: "unknown migration version", Version: version, Err: fs.ErrNotExist}
		}
		if version != int64(count+1) {
			return 0, &diagnostic.StepError{Step: "gap in migration history", Version: version, Err: fs.ErrInvalid}
		}
		if name != chain[count].name {
			// Never copy the name supplied by the database into a log field.
			return 0, &diagnostic.StepError{Step: "migration name mismatch", Version: version, Err: fs.ErrInvalid}
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return 0, &diagnostic.StepError{Step: "read migration history", Err: err}
	}
	return count, nil
}

func (m migration) apply(ctx context.Context, tx pgx.Tx, direction string, files fs.FS) error {
	filename := m.name + "." + direction + ".sql"
	query, err := fs.ReadFile(files, filename)
	if err != nil {
		return &diagnostic.StepError{Step: "read migration", Migration: filename, Version: m.version, Err: err}
	}
	if len(strings.TrimSpace(string(query))) == 0 {
		return &diagnostic.StepError{Step: "empty migration", Migration: filename, Version: m.version, Err: fs.ErrInvalid}
	}
	if _, err = tx.Exec(ctx, string(query)); err != nil {
		return &diagnostic.StepError{Step: "execute migration", Migration: filename, Version: m.version, Err: err}
	}
	if direction == "up" {
		_, err = tx.Exec(ctx, "INSERT INTO tp_schema_migrations (version, name) VALUES ($1, $2)", m.version, m.name)
	} else {
		_, err = tx.Exec(ctx, "DELETE FROM tp_schema_migrations WHERE version = $1", m.version)
	}
	if err != nil {
		return &diagnostic.StepError{Step: "update migration history", Migration: filename, Version: m.version, Err: err}
	}
	return nil
}
