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
	// ReservedID is reserved by the batch adapter so later operations can
	// address a new item, booking or page. Creation never accepts a client ID.
	ReservedID      string   `json:"-"`
	NewCandidateIDs []string `json:"-"`
	// CandidateID comes from a path parameter or the typed MCP adapter.
	CandidateID string `json:"candidate_id,omitempty"`
	// ObjectKey identifies a one-use upload. Only the stable content
	// digest in Input participates in idempotency, never the random key.
	ObjectKey string `json:"-"`
	// ObjectChecks belongs to a single upload. Each entry records whether
	// this process has stored or verified those bytes outside the transaction.
	ObjectChecks map[string]bool `json:"-"`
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
	readPlan           state.ReadPlan
	HumanOnly          bool
	RequireIdempotency bool
	CreateBook         bool
	Join               bool
	Unarchive          bool
	AllowDeleted       bool
	History            bool
	Snapshots          bool
	NoAppend           bool
}

// A View holds a transaction-local book. Only copy-returning query methods
// are exported. A View is valid only during its callback.
type View struct {
	Actor  core.Actor
	BookID string
	Now    time.Time
	image  *state.Image
	engine *Engine
	// Only tombstones produced by this very revert may be ignored when
	// undoing an earlier creation in the same set.
	retracted map[core.Key]bool
	// Built only for journal edits and replay, never exposed by projections.
	authoredJournals map[string]bool
}

// Editor can submit versioned intents but cannot execute SQL or commit.
type Editor struct {
	*View
	group         *state.Group
	delta         *state.Delta
	linkedThrough int
	previous      *state.Image
	fromSnapshot  bool
	insertAfter   map[string]string // pending item placement by operation ID
}

// Handler is installed by a domain module at startup.
type Handler func(*Editor, Command) (Result, error)

// Projection computes the representation used for both reads and conflicts.
type Projection func(*View, core.Record) core.Data

// Guard rechecks resource-specific invariants against the current book when
// an older image would be applied by undo, confirmation or trash recovery.
type Guard func(*View, *core.Record, core.Record) error

type binding struct {
	policy Policy
	handle Handler
}

// Engine is shared across transports. Registrations finish before serving.
type Engine struct {
	db           state.Repository
	now          func() time.Time
	commands     map[string]binding
	projections  map[string]Projection
	guards       map[string]Guard
	itemPosition func(*View, core.Record, []core.Record, *string) string
	links        []link
	settled      func(*View) (bool, error)
}

// NewWithRepository accepts only repositories inside this package tree.
func NewWithRepository(db state.Repository) *Engine {
	e := &Engine{db: db, now: time.Now, commands: make(map[string]binding), projections: make(map[string]Projection), guards: make(map[string]Guard)}
	e.Register("revertChangeSet", Policy{History: true, NoAppend: true}, revert)
	e.Register("undoChange", Policy{History: true, NoAppend: true}, revert)
	e.Register("confirmChangeSet", Policy{History: true, NoAppend: true, HumanOnly: true}, decide)
	e.Register("discardChangeSet", Policy{History: true, NoAppend: true, HumanOnly: true}, decide)
	e.Register("restoreTrashEntry", Policy{History: true}, recoverTrash)
	e.Register("describeChange", Policy{History: true, NoAppend: true}, describe)
	return e
}

// CheckSettlement installs the ledger's definition of a settled book.
func (e *Engine) CheckSettlement(check func(*View) (bool, error)) {
	if check == nil || e.settled != nil {
		panic("invalid settlement registration")
	}
	e.settled = check
}

// Guard registers one resource-specific replay check.
func (e *Engine) Guard(kind string, fn Guard) {
	if kind == "" || fn == nil || e.guards[kind] != nil {
		panic("invalid guard registration")
	}
	e.guards[kind] = fn
}

// PositionItem places a held creation or move against the live timeline
// and any leg deletions in the same command.
// An empty result skips the command, including those deletions.
func (e *Engine) PositionItem(fn func(*View, core.Record, []core.Record, *string) string) {
	if fn == nil || e.itemPosition != nil {
		panic("invalid item position registration")
	}
	e.itemPosition = fn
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
