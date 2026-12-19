// Package changes is the sole writer of travel book entities.
package changes

import (
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Command is transport-independent. Target and Version are never read from
// editable fields. A nil version differs from an explicit day version zero.
type Command struct {
	Name    string    `json:"name"`
	Target  string    `json:"target"`
	Version *int64    `json:"version"`
	Input   core.Data `json:"input"`
}

// Request binds a command to the authenticated endpoint and its book.
type Request struct {
	Actor          core.Actor
	BookID         string
	GroupID        string
	IdempotencyKey string
}

// Result is committed and replayed as one unit. A zero GroupID means that
// a successful no-op must not emit X-Change-Set.
type Result struct {
	Status  int
	Body    any
	GroupID string
}

// Policy is configured at registration, never selected by a client.
type Policy struct {
	HumanOnly    bool
	CreateBook   bool
	Join         bool
	Unarchive    bool
	AllowDeleted bool
	History      bool
}

// A View holds a transaction-local book. Only copy-returning query methods
// are exported. A View is valid only during its callback.
type View struct {
	Actor  core.Actor
	BookID string
	Now    time.Time
	image  *state.Image
	engine *Engine
}

// Editor can submit versioned intents but cannot execute SQL or commit.
type Editor struct {
	*View
	group *state.Group
	delta *state.Delta
}

// Handler is installed by a domain module at startup.
type Handler func(*Editor, Command) (Result, error)

// Projection computes the representation used for both reads and conflicts.
type Projection func(*View, core.Record) core.Data
type binding struct {
	policy Policy
	handle Handler
}

// Engine is shared across transports. Registrations finish before serving.
type Engine struct {
	db          state.Repository
	now         func() time.Time
	commands    map[string]binding
	projections map[string]Projection
}

// NewWithRepository accepts only repositories inside this package tree.
func NewWithRepository(db state.Repository) *Engine {
	return &Engine{db: db, now: time.Now, commands: make(map[string]binding), projections: make(map[string]Projection)}
}

// Register associates one trusted policy with an operation.
func (e *Engine) Register(name string, policy Policy, handler Handler) {
	if name == "" || handler == nil || e.commands[name].handle != nil || policy.Join && !policy.HumanOnly || policy.CreateBook && policy.Join {
		panic("invalid command registration")
	}
	e.commands[name] = binding{policy: policy, handle: handler}
}

// Project registers the resource's canonical, viewer-specific output.
func (e *Engine) Project(kind string, fn Projection) {
	if kind == "" || fn == nil || e.projections[kind] != nil {
		panic("invalid projection registration")
	}
	e.projections[kind] = fn
}
