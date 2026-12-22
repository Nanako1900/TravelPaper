// Package state defines the persistence boundary of the change engine.
// Only packages inside changes can access the transaction or submit a delta.
package state

import (
	"context"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// ReadPlan restricts read-only transactions. An empty plan keeps the
// ordinary book image. Only activity needs page coordinates up front.
type ReadPlan struct {
	Attention bool
	Trash     bool
	Activity  *Activity
}

// Activity selects a window of visible groups, in descending history order.
type Activity struct {
	Cursor, Status string
	Limit          int
}

// Scope selects one consistent view. Member checks in the query run before
// loading data. Only create and verified invitations omit UserID.
type Scope struct {
	BookID    string
	UserID    string
	ReadPlan  ReadPlan
	Write     bool
	History   bool
	Snapshots bool
	OpeningID string
	AlbumID   string
	// Recovery permits a last-departure check before loading the book.
	// The engine still verifies web identity, operation and expiry.
	Recovery bool
	// Withdrawal is set only for a standalone web cancellation. It never
	// applies to reads, appended writes, or general change-set access.
	Withdrawal *Withdrawal
	Grant      *Grant
	Now        time.Time
	// Clock is sampled once after waiting for locks. Tests may instead
	// supply a fixed Now to exercise a specific boundary.
	Clock  func() time.Time
	Replay *Fingerprint
}

// Withdrawal identifies either a specific payment version or its entire
// original one-operation group. Both proofs are checked under the book lock.
type Withdrawal struct {
	TransferID, GroupID string
	Version             int64
}

// Grant binds a writer to the connection resolved by the HTTP layer.
// Storage checks it again while holding the book lock.
type Grant struct {
	ID, UserID     string
	Creating, Hold bool
}

// Fingerprint contains digests only. Lock the key before locking a book.
type Fingerprint struct {
	Actor, Key, Request [32]byte
}

// Memo is a previously completed command committed atomically with the group.
type Memo struct {
	MemberID string
	Request  [32]byte
	Status   int
	Body     []byte
	GroupID  string
}

// Group belongs to a single actor. Held proposals never change live records.
type Group struct {
	ID, BookID, UserID, MemberID string
	Via                          core.Via
	ConnectionID, ClientName     string
	PreSnapshotID                string
	Restored                     bool // derived from the linked auto_restore snapshot
	Closed                       bool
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
	CommandID   string           `json:",omitempty"` // first op of a compound pending edit
	Reverses    string           `json:",omitempty"`
	Restoring   bool             `json:",omitempty"`
	Day         string           `json:",omitempty"` // held reorder precondition
	DayVersions map[string]int64 `json:",omitempty"`
	InsertAfter *string          `json:",omitempty"` // empty means first, nil for timed creations and legacy moves
	Explicit    core.Data        `json:",omitempty"` // submitted PATCH field names, never the request body
	Seq         int
	Action      string
	Before      *core.Record
	After       core.Record
	Fields      []core.Data
}

// Snapshot is an immutable before-image. Seq distinguishes two saves
// with the same timestamp. Day is the local date at the destination.
type Snapshot struct {
	ID, BookID, Kind, MemberID, GroupID, Day string
	PrivateTo                                string // upload or expense account for a private daily save
	Name                                     *string
	CreatedAt                                time.Time
	Records                                  map[core.Key]core.Record
	Seq                                      int64
	Hidden                                   bool // derived from marker operations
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
	AsOf      time.Time
	Records   map[core.Key]core.Record
	Groups    map[string]*Group
	Sources   map[core.Key]*Group
	Snapshots map[string]*Snapshot
	Reversed  map[string]string
	Trash     map[string]Trash
	Replay    *Memo
	// Current edits selected separately from whole-book restores, which can overlap.
	ExpenseEdits []Operation
	// Derived from account rows and excluded from history snapshots.
	Avatars map[string]*string
}

// NewImage returns an initialized empty image for a new book.
func NewImage() *Image {
	return &Image{
		Records: make(map[core.Key]core.Record), Groups: make(map[string]*Group),
		Reversed: make(map[string]string), Trash: make(map[string]Trash),
		Avatars: make(map[string]*string), Sources: make(map[core.Key]*Group),
		Snapshots: make(map[string]*Snapshot),
	}
}

// Delta lists only touched rows. Operations are inserted once. Group updates
// never overwrite the operations on an existing group.
type Delta struct {
	UploadBytes                int64 // newly staged logical attachments, never a restore or approval
	AddSnapshots               []*Snapshot
	RemoveSnapshots            []string
	GrantConnection, GrantUser string
	Records                    []core.Record
	Recreate                   map[core.Key]int64
	Groups                     []*Group
	Ops                        []Operation
	Reversed                   map[string]string
	AddTrash                   []Trash
	RemoveTrash                []string
	Memo                       *Memo
}

// ShareLink is the indexed candidate for anonymous admission, not an
// authorization to return content. The reader rechecks it with the book.
type ShareLink struct {
	BookID string
	Grant  core.Data
	AsOf   time.Time
}

// Repository controls transaction lifetime. A nil delta means no writes,
// even for a write transaction. Never pass a live image to client code.
type Repository interface {
	Run(context.Context, Scope, func(*Image) (*Delta, error)) error
	BookIDs(context.Context, string) ([]string, error)
	Openings(context.Context, string) (map[string]string, error)
	InviteBook(context.Context, string) (string, error)
	ShareBook(context.Context, string) (ShareLink, error)
	Purge(context.Context, time.Time) (int64, error)
}
