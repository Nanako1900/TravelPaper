package changes

import (
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/storage"
	"github.com/jackc/pgx/v5/pgxpool"
)

// New binds an engine to the service's PostgreSQL pool.
func New(pool *pgxpool.Pool) *Engine { return NewWithRepository(storage.New(pool)) }
