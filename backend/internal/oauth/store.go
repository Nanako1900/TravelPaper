// Package oauth implements TravelPaper's public-client authorization server.
// It is independent of the OAuth client used for website login.
package oauth

import (
	"context"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Client is an unprivileged public client registered with the site.
type Client struct {
	ID, Name     string
	RedirectURIs []string
	Refresh      bool
}

// Grant is the human's choice, made against their actual memberships.
type Grant struct {
	UserID, ClientID, RedirectURI, Challenge, Scope string
	BookIDs                                         []string
	Write, CanCreateBooks, HoldChanges              bool
}

// Code identifies an authorization code and the proof that must match it.
// Challenge is the S256 digest, never the verifier itself.
type Code struct {
	Hash                             [32]byte
	ClientID, RedirectURI, Challenge string
}

// Pair holds digests only. The refresh digest is ignored for online grants.
type Pair struct {
	Access, Refresh [32]byte
}

// Lifetimes used by both token responses and the persistent account store.
const (
	AccessLifetime  = time.Hour
	RefreshLifetime = 30 * 24 * time.Hour
	CodeLifetime    = 5 * time.Minute
)

// Connection is safe to return only to its owner.
type Connection struct {
	ID             string     `json:"id"`
	ClientName     string     `json:"client_name"`
	BookIDs        []string   `json:"book_ids"`
	Access         string     `json:"access"`
	CanCreateBooks bool       `json:"can_create_books"`
	HoldChanges    bool       `json:"hold_changes"`
	LastUsedAt     *time.Time `json:"last_used_at"`
	Version        int64      `json:"version"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// Store manages account and authorization state only. RegisterClient returns
// rate_limited when the unused registration pool is full. Unknown client
// and connection IDs yield not_found. Invalid, expired or mismatched grants
// and tokens yield unauthenticated. Exchange and Rotate return the exact
// space-delimited grant scope, including offline_access when granted.
type Store interface {
	RegisterClient(context.Context, Client) error
	FindClient(context.Context, string) (Client, error)
	SaveCode(context.Context, [32]byte, Grant) error
	Exchange(context.Context, Code, Pair) (string, error)
	Rotate(context.Context, string, [32]byte, Pair) (string, error)
	RevokeToken(context.Context, string, [32]byte) error
	ResolveToken(context.Context, [32]byte) (core.Actor, error)

	Connections(context.Context, string) ([]Connection, error)
	PatchConnection(ctx context.Context, userID, id string, version int64, patch core.Data) (Connection, error)
	DeleteConnection(ctx context.Context, userID, id string, version int64) error
}
