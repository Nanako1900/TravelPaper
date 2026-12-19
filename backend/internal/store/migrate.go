// Package store contains the database boundary and migration runner used by the
// application. Business repositories are added by later milestones.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const migrationTable = "tp_schema_migrations"

// Migration is one versioned database change. Up and Down contain SQL run in a
// transaction by Migrator.
type Migration struct {
	Version int
	Name    string
	Up      string
	Down    string
}

// Migrator applies ordered migrations to PostgreSQL. It deliberately accepts
// *sql.DB so callers can use any PostgreSQL driver and tests can use a real
// database/sql test driver without coupling the store package to a driver.
type Migrator struct {
	db         *sql.DB
	migrations []Migration
}

// NewMigrator creates a migration runner. Migrations must have unique,
// positive versions and non-empty SQL in both directions.
func NewMigrator(db *sql.DB, migrations []Migration) (*Migrator, error) {
	if db == nil {
		return nil, errors.New("database is required")
	}
	if err := validateMigrations(migrations); err != nil {
		return nil, err
	}
	ordered := append([]Migration(nil), migrations...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Version < ordered[j].Version })
	return &Migrator{db: db, migrations: ordered}, nil
}

// Up applies all migrations not recorded in the migration table.
func (m *Migrator) Up(ctx context.Context) error {
	if err := m.ensureTable(ctx); err != nil {
		return fmt.Errorf("ensure migration table: %w", err)
	}
	applied, err := m.applied(ctx)
	if err != nil {
		return err
	}
	for _, migration := range m.migrations {
		if applied[migration.Version] {
			continue
		}
		if err := m.apply(ctx, migration, true); err != nil {
			return fmt.Errorf("apply migration %04d_%s: %w", migration.Version, migration.Name, err)
		}
	}
	return nil
}

// Down rolls back the latest steps. A zero value is rejected to avoid an
// accidental destructive command.
func (m *Migrator) Down(ctx context.Context, steps int) error {
	if steps < 1 {
		return errors.New("steps must be at least 1")
	}
	if err := m.ensureTable(ctx); err != nil {
		return fmt.Errorf("ensure migration table: %w", err)
	}
	applied, err := m.applied(ctx)
	if err != nil {
		return err
	}
	appliedCount := 0
	for _, migration := range m.migrations {
		if applied[migration.Version] {
			appliedCount++
		}
	}
	if appliedCount < steps {
		return fmt.Errorf("cannot roll back %d migration(s), only %d applied", steps, appliedCount)
	}
	count := 0
	for i := len(m.migrations) - 1; i >= 0 && count < steps; i-- {
		migration := m.migrations[i]
		if !applied[migration.Version] {
			continue
		}
		if err := m.apply(ctx, migration, false); err != nil {
			return fmt.Errorf("rollback migration %04d_%s: %w", migration.Version, migration.Name, err)
		}
		count++
	}
	if count != steps {
		return fmt.Errorf("cannot roll back %d migration(s), only %d applied", steps, count)
	}
	return nil
}

func (m *Migrator) ensureTable(ctx context.Context) error {
	const query = `CREATE TABLE IF NOT EXISTS tp_schema_migrations (
		version integer PRIMARY KEY,
		name text NOT NULL,
		applied_at timestamptz NOT NULL DEFAULT now()
	)`
	_, err := m.db.ExecContext(ctx, query)
	return err
}

func (m *Migrator) applied(ctx context.Context) (map[int]bool, error) {
	rows, err := m.db.QueryContext(ctx, "SELECT version FROM tp_schema_migrations")
	if err != nil {
		return nil, fmt.Errorf("read applied migrations: %w", err)
	}
	defer rows.Close()
	result := make(map[int]bool)
	for rows.Next() {
		var version int
		if err := rows.Scan(&version); err != nil {
			return nil, fmt.Errorf("scan applied migration: %w", err)
		}
		result[version] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate applied migrations: %w", err)
	}
	return result, nil
}

func (m *Migrator) apply(ctx context.Context, migration Migration, up bool) error {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	query := migration.Down
	if up {
		query = migration.Up
	}
	if _, err := tx.ExecContext(ctx, query); err != nil {
		_ = tx.Rollback()
		return err
	}
	if up {
		_, err = tx.ExecContext(ctx, "INSERT INTO tp_schema_migrations (version, name) VALUES ($1, $2)", migration.Version, migration.Name)
	} else {
		_, err = tx.ExecContext(ctx, "DELETE FROM tp_schema_migrations WHERE version = $1", migration.Version)
	}
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

var migrationNamePattern = regexp.MustCompile(`^(\d+)_([a-z0-9][a-z0-9_-]*)\.up\.sql$`)

// LoadMigrations reads paired <version>_<name>.up.sql and .down.sql files from
// an fs.FS. It is intentionally filesystem-agnostic so binaries, tests, and
// deployment tooling can choose os.DirFS or embed.FS.
func LoadMigrations(fsys fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read migrations directory: %w", err)
	}
	var migrations []Migration
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".up.sql") {
			continue
		}
		match := migrationNamePattern.FindStringSubmatch(entry.Name())
		if match == nil {
			return nil, fmt.Errorf("invalid migration filename %q", entry.Name())
		}
		version, err := strconv.Atoi(match[1])
		if err != nil {
			return nil, fmt.Errorf("invalid migration version %q: %w", match[1], err)
		}
		downName := strings.TrimSuffix(entry.Name(), ".up.sql") + ".down.sql"
		down, err := fs.ReadFile(fsys, downName)
		if err != nil {
			return nil, fmt.Errorf("read down migration %q: %w", downName, err)
		}
		up, err := fs.ReadFile(fsys, entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read up migration %q: %w", entry.Name(), err)
		}
		migrations = append(migrations, Migration{Version: version, Name: match[2], Up: string(up), Down: string(down)})
	}
	if err := validateMigrations(migrations); err != nil {
		return nil, err
	}
	sort.Slice(migrations, func(i, j int) bool { return migrations[i].Version < migrations[j].Version })
	return migrations, nil
}

func validateMigrations(migrations []Migration) error {
	seen := make(map[int]struct{}, len(migrations))
	for _, migration := range migrations {
		if migration.Version < 1 {
			return fmt.Errorf("migration version must be positive: %d", migration.Version)
		}
		if _, exists := seen[migration.Version]; exists {
			return fmt.Errorf("duplicate migration version: %d", migration.Version)
		}
		seen[migration.Version] = struct{}{}
		if strings.TrimSpace(migration.Name) == "" {
			return fmt.Errorf("migration %d has an empty name", migration.Version)
		}
		if strings.TrimSpace(migration.Up) == "" || strings.TrimSpace(migration.Down) == "" {
			return fmt.Errorf("migration %d must have up and down SQL", migration.Version)
		}
	}
	return nil
}

// MigrationDir returns the conventional path for the migration directory when
// invoked from the backend module root.
func MigrationDir() string { return filepath.Join(".", "migrations") }
