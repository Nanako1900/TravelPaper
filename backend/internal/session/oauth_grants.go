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
	offlineScope     = "mcp offline_access"
	maxUnusedClients = 4096
	codeSeconds      = int64(oauth.CodeLifetime / time.Second)
	accessSeconds    = int64(oauth.AccessLifetime / time.Second)
	refreshSeconds   = int64(oauth.RefreshLifetime / time.Second)
)

// RegisterClient persists the public metadata accepted by the registration endpoint.
func (s Reader) RegisterClient(ctx context.Context, c oauth.Client) error {
	if !core.ValidID(c.ID) {
		return core.Invalid("client_id")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return diagnostic.At("session", "begin client registration", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Serialize registrations across processes. Count in a new statement so a
	// waiter sees the client committed by the previous holder of the lock.
	if _, err = tx.Exec(ctx, "LOCK TABLE tp_oauth_clients IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return diagnostic.At("session", "lock client registrations", err)
	}
	tag, err := tx.Exec(ctx, `WITH unused AS (
		SELECT FROM tp_oauth_clients c
		WHERE NOT EXISTS (SELECT FROM tp_oauth_codes o WHERE o.client_id = c.id)
		  AND NOT EXISTS (SELECT FROM tp_ai_connections a WHERE a.client_id = c.id)
		LIMIT $5
	)
	INSERT INTO tp_oauth_clients(id, client_name, redirect_uris, refresh)
	SELECT $1, $2, $3, $4 WHERE (SELECT count(*) FROM unused) < $5`,
		c.ID, c.Name, c.RedirectURIs, c.Refresh, maxUnusedClients)
	if err != nil {
		return diagnostic.At("session", "register public client", err)
	}
	if tag.RowsAffected() == 0 {
		return &core.Error{Code: core.RateLimited}
	}
	return diagnostic.At("session", "commit client registration", tx.Commit(ctx))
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
		(g.Scope != "mcp" && g.Scope != offlineScope) || hash == [32]byte{} || (!g.Write && g.CanCreateBooks) {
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
		WHERE c.id = $3 AND ($6 = 'mcp' OR c.refresh) FOR KEY SHARE OF c`,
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
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return "", diagnostic.At("session", "begin code exchange", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id := core.NewID()
	var scope string
	err = tx.QueryRow(ctx, `WITH consent AS (
		DELETE FROM tp_oauth_codes WHERE code_hash = $1 AND client_id = $2
			AND ($3::text = '' OR redirect_uri = $3) AND challenge = $4 AND expires_at > clock_timestamp()
		RETURNING user_id, client_id, scope, book_ids, access, can_create_books, hold_changes,
			code_hash, challenge, redirect_uri
	)
	INSERT INTO tp_ai_connections(id, user_id, client_id, scope, book_ids, access,
		can_create_books, hold_changes, source_code_hash, source_challenge, source_redirect_hash, expires_at)
	SELECT $5, user_id, client_id, scope, book_ids, access, (access = 'write' AND can_create_books), hold_changes,
		code_hash, challenge, sha256(convert_to(redirect_uri, 'UTF8')),
		now() + (CASE WHEN scope = 'mcp' THEN $6::bigint ELSE $7::bigint END) * interval '1 second'
	FROM consent RETURNING scope`, code.Hash[:], code.ClientID, code.RedirectURI, code.Challenge,
		id, accessSeconds, refreshSeconds).Scan(&scope)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", rejectCode(ctx, tx, code)
	}
	if err != nil {
		return "", diagnostic.At("session", "exchange authorization code", err)
	}
	return issueTokens(ctx, tx, id, scope, pair)
}

// A concurrent winner may have committed while DELETE waited. Check its
// binding in a fresh snapshot before revoking the entire token family.
func rejectCode(ctx context.Context, tx pgx.Tx, code oauth.Code) error {
	_, err := tx.Exec(ctx, `DELETE FROM tp_ai_connections
		WHERE source_code_hash = $1 AND client_id = $2 AND source_challenge = $3
		  AND ($4::text = '' OR source_redirect_hash = sha256(convert_to($4, 'UTF8')))`,
		code.Hash[:], code.ClientID, code.Challenge, code.RedirectURI)
	if err != nil {
		return diagnostic.At("session", "revoke replayed code", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return diagnostic.At("session", "commit code replay revocation", err)
	}
	return unauthenticated()
}
