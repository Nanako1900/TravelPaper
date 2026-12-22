// Package core defines the shared vocabulary for web, MCP and read-only links.
// It deliberately has no dependency on HTTP or a database driver.
package core

import "errors"

// ErrTooLarge applies to a whole request or an individual uploaded file.
var ErrTooLarge = errors.New("request body too large")

// ErrStorageUnavailable refuses new uploads without disabling ordinary book writes.
var ErrStorageUnavailable = errors.New("storage unavailable")

// ErrFileBusy signals temporary exhaustion of file response capacity.
var ErrFileBusy = &Error{Code: RateLimited}

// Via identifies how an actor reached the core.
type Via string

// Entry points defined by the architecture.
const (
	Web   Via = "web"
	MCP   Via = "mcp"
	Share Via = "share"
)

// Actor is resolved by the entry point, never decoded from a request body.
// MemberID is book-specific. AIConnectionID only applies to MCP.
type Actor struct {
	UserID string
	// Account supplies the verified profile for creating and joining books.
	// It never grants access. The gate uses UserID and stored bindings.
	Account        *User
	MemberID       string
	Via            Via
	AIConnectionID string
	Connection     *Connection
}

// Code identifies a domain error independently of transport status codes.
type Code string

// Stable error codes shared by all entry points.
const (
	InvalidRequest      Code = "invalid_request"
	Unauthenticated     Code = "unauthenticated"
	Forbidden           Code = "forbidden"
	HumanOnly           Code = "human_only"
	NotFound            Code = "not_found"
	VersionConflict     Code = "version_conflict"
	NeedsSecondApproval Code = "needs_second_approval"
	BookArchived        Code = "book_archived"
	TransferAlreadySent Code = "transfer_already_sent"
	RuleViolation       Code = "rule_violation"
	RateLimited         Code = "rate_limited"
	Internal            Code = "internal"
)

// Error carries only contract fields. Current must be a projection visible
// to this actor. Wrap the error to add private context, never put it in Current.
type Error struct {
	Code    Code
	Fields  []string
	Rule    string
	Current any
}

func (e *Error) Error() string { return string(e.Code) }
