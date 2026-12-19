// Package state defines the persistence boundary of the change engine.
// Only packages inside changes can access the transaction or submit a delta.
package state

import (
	"context"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Scope selects one consistent view. Member checks in the query run before
// loading data. Only create and verified invitations omit UserID.
type Scope struct {
	BookID  string
	UserID  string
	Write   bool
	History bool
	Now     time.Time
	// Clock is sampled once after waiting for locks. Tests may instead
	// supply a fixed Now to exercise a specific boundary.
	Clock  func() time.Time
	Replay *Fingerprint
}

// Fingerprint contains digests only. Lock the key before locking a book.
type Fingerprint struct {
	Actor, Key, Request [32]byte
}

// Memo is a previously completed command committed atomically with the group.
type Memo struct {
	Request [32]byte
	Status  int
	Body    []byte
	GroupID string
}

// Group belongs to a single actor. Held proposals never change live records.
type Group struct {
	ID, BookID, UserID, MemberID string
	Via                          core.Via
	ConnectionID, ClientName     string
	Summary                      *string
	Status                       string
	CreatedAt, UpdatedAt         time.Time
	Pending                      []Operation
	Ops                          []Operation
}

// Operation is append-only. Before and After include each version, owner,
// timestamps, order key and deletion marker. A nil Before means creation.
type Operation struct {
	ID, GroupID string
	Seq         int
	Action      string
	Before      *core.Record
	After       core.Record
	Fields      []core.Data
}

// Trash identifies one specific deletion, not a reusable entity address.
type Trash struct {
	ID, BookID           string
	Key                  core.Key
	Version              int64
	MemberID             string
	DeletedAt, ExpiresAt time.Time
}

// Image is discarded at transaction end, including on failure.
type Image struct {
	AsOf     time.Time
	Records  map[core.Key]core.Record
	Groups   map[string]*Group
	Reversed map[string]string
	Trash    map[string]Trash
	Replay   *Memo
	// Derived from the original group and account rows, never persisted
	// in an edit or included in a public history snapshot.
	ReplayMember string
	Avatars      map[string]*string
}

// NewImage returns an initialized empty image for a new book.
func NewImage() *Image {
	return &Image{Records: make(map[core.Key]core.Record), Groups: make(map[string]*Group), Reversed: make(map[string]string), Trash: make(map[string]Trash), Avatars: make(map[string]*string)}
}

// Delta lists only touched rows. Operations are inserted once. Group updates
// never overwrite the operations on an existing group.
type Delta struct {
	Records     []core.Record
	Groups      []*Group
	Ops         []Operation
	Reversed    map[string]string
	AddTrash    []Trash
	RemoveTrash []string
	Memo        *Memo
}

// Repository controls transaction lifetime. A nil delta means no writes,
// even for a write transaction. Never pass a live image to client code.
type Repository interface {
	Run(context.Context, Scope, func(*Image) (*Delta, error)) error
	BookIDs(context.Context, string) ([]string, error)
	InviteBook(context.Context, string) (string, error)
	Purge(context.Context, time.Time) (int64, error)
}
