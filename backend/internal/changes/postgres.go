package changes

import (
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/capacity"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/storage"
	"github.com/jackc/pgx/v5/pgxpool"
)

// New binds an engine to the service's PostgreSQL pool.
func New(pool *pgxpool.Pool) *Engine {
	return NewWithRepository(storage.New(pool))
}

// NewWithQuotas applies the configured global and per-account limits.
func NewWithQuotas(pool *pgxpool.Pool, quotas capacity.Quotas) *Engine {
	return NewWithRepository(storage.NewWithQuotas(pool, quotas))
}

// FileRegistry reserves objects for transactional adoption and cleanup.
func (e *Engine) FileRegistry() object.Registry {
	registry, _ := e.db.(object.Registry)
	return registry
}
