package database

import (
	"context"
	"database/sql"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// Pinger is the part of sql.DB used by readiness checks.
type Pinger interface {
	PingContext(context.Context) error
}

// Open creates a PostgreSQL connection pool. The caller owns its lifecycle.
func Open(_ context.Context, databaseURL string) (*sql.DB, error) {
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	return db, nil
}
