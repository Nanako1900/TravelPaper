package changes

import (
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/capacity"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/storage"
	"github.com/jackc/pgx/v5/pgxpool"
)

// New binds the engine to PostgreSQL. An optional quota configuration
// overrides the default limits for uploads by account and site.
func New(pool *pgxpool.Pool, quotas ...capacity.Quotas) *Engine {
	return NewWithRepository(storage.New(pool, quotas...))
}

// FileRegistry reserves objects for transactional adoption and cleanup.
func (e *Engine) FileRegistry() object.Registry {
	registry, _ := e.db.(object.Registry)
	return registry
}
