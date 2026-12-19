package session

import (
	"context"
	"errors"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/oauth"
	"github.com/jackc/pgx/v5"
)

var _ oauth.Store = Reader{}

const (
	offlineScope   = "mcp offline_access"
	codeSeconds    = int64(oauth.CodeLifetime / time.Second)
	accessSeconds  = int64(oauth.AccessLifetime / time.Second)
	refreshSeconds = int64(oauth.RefreshLifetime / time.Second)
)

// RegisterClient persists the public metadata accepted by the registration endpoint.
func (s Reader) RegisterClient(ctx context.Context, c oauth.Client) error {
	if !core.ValidID(c.ID) {
		return core.Invalid("client_id")
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO tp_oauth_clients(id, client_name, redirect_uris, refresh)
		VALUES ($1, $2, $3, $4)`, c.ID, c.Name, c.RedirectURIs, c.Refresh)
	return diagnostic.At("session", "register public client", err)
}

// FindClient only accepts the canonical public identifier issued at registration.
func (s Reader) FindClient(ctx context.Context, id string) (oauth.Client, error) {
	if !core.ValidID(id) {
		return oauth.Client{}, &core.Error{Code: core.NotFound}
	}
	c := oauth.Client{ID: id}
	err := s.pool.QueryRow(ctx, `SELECT client_name, redirect_uris, refresh FROM tp_oauth_clients
		WHERE id = $1`, id).Scan(&c.Name, &c.RedirectURIs, &c.Refresh)
	if errors.Is(err, pgx.ErrNoRows) {
		return oauth.Client{}, &core.Error{Code: core.NotFound}
	}
	if err != nil {
		return oauth.Client{}, diagnostic.At("session", "find public client", err)
	}
	return c, nil
}

// SaveCode binds the exact redirect URI validated by the authorization endpoint,
// including the chosen loopback port. No connection exists until exchange.
func (s Reader) SaveCode(ctx context.Context, hash [32]byte, g oauth.Grant) error {
	if !core.ValidID(g.ClientID) || !core.ValidID(g.UserID) || g.Challenge == "" || g.RedirectURI == "" ||
		(g.Scope != "mcp" && g.Scope != offlineScope) || hash == [32]byte{} {
		return unauthenticated()
	}
	access := "read"
	if g.Write {
		access = "write"
	}
	tag, err := s.pool.Exec(ctx, `INSERT INTO tp_oauth_codes
		(code_hash, user_id, client_id, redirect_uri, challenge, scope, book_ids, access,
		 can_create_books, hold_changes, expires_at)
		SELECT $1, u.id, c.id, $4, $5, $6, coalesce($7::text[]::uuid[], '{}'), $8, $9, $10,
			now() + $11 * interval '1 second'
		FROM tp_oauth_clients c JOIN tp_users u ON u.id = $2
		WHERE c.id = $3 AND ($6 = 'mcp' OR c.refresh)`,
		hash[:], g.UserID, g.ClientID, g.RedirectURI, g.Challenge, g.Scope,
		g.BookIDs, access, g.CanCreateBooks, g.HoldChanges, codeSeconds)
	if err != nil {
		return diagnostic.At("session", "save authorization code", err)
	}
	if tag.RowsAffected() != 1 {
		return unauthenticated()
	}
	return nil
}

// Exchange consumes the bound code, creates a connection and issues its
// tokens in one transaction. Any issuance failure rolls back all three.
func (s Reader) Exchange(ctx context.Context, code oauth.Code, pair oauth.Pair) (string, error) {
	if !core.ValidID(code.ClientID) {
		return "", unauthenticated()
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", diagnostic.At("session", "begin code exchange", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id := core.NewID()
	var scope string
	err = tx.QueryRow(ctx, `WITH consent AS (
		DELETE FROM tp_oauth_codes WHERE code_hash = $1 AND client_id = $2
			AND ($3::text = '' OR redirect_uri = $3) AND challenge = $4 AND expires_at > clock_timestamp()
		RETURNING user_id, client_id, scope, book_ids, access, can_create_books, hold_changes
	)
	INSERT INTO tp_ai_connections(id, user_id, client_id, scope, book_ids, access,
		can_create_books, hold_changes, expires_at)
	SELECT $5, user_id, client_id, scope, book_ids, access, can_create_books, hold_changes,
		now() + (CASE WHEN scope = 'mcp' THEN $6::bigint ELSE $7::bigint END) * interval '1 second'
	FROM consent RETURNING scope`, code.Hash[:], code.ClientID, code.RedirectURI, code.Challenge,
		id, accessSeconds, refreshSeconds).Scan(&scope)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", unauthenticated()
	}
	if err != nil {
		return "", diagnostic.At("session", "exchange authorization code", err)
	}
	return issueTokens(ctx, tx, id, scope, pair)
}
