package session

import (
	"context"
	"errors"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/oauth"
	"github.com/jackc/pgx/v5"
)

// issueTokens commits only after the complete pair has been persisted. An
// online grant never acquires a refresh token, even if a digest was provided.
func issueTokens(ctx context.Context, tx pgx.Tx, id, scope string, pair oauth.Pair) (string, error) {
	if pair.Access == [32]byte{} || (scope == offlineScope && pair.Refresh == [32]byte{}) {
		return "", unauthenticated()
	}
	_, err := tx.Exec(ctx, `INSERT INTO tp_oauth_tokens(token_hash, connection_id, kind, expires_at)
		SELECT digest, $1, kind, now() + seconds * interval '1 second'
		FROM (VALUES ('access', $2::bytea, $3::bigint), ('refresh', $4::bytea, $5::bigint))
			AS issued(kind, digest, seconds)
		WHERE kind = 'access' OR $6`,
		id, pair.Access[:], accessSeconds, pair.Refresh[:], refreshSeconds, scope == offlineScope)
	if err != nil {
		return "", diagnostic.At("session", "save issued tokens", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return "", diagnostic.At("session", "commit issued tokens", err)
	}
	return scope, nil
}

// The old consent page allowed an ineffective "create" flag with read
// access. Clear it and advance the settings version on the first use.
// Ordinary access and rotation must not change the settings version.
const normalizeGrant = `can_create_books = (access = 'write' AND can_create_books),
  version = CASE WHEN access = 'read' AND can_create_books THEN version + 1 ELSE version END,
  updated_at = CASE WHEN access = 'read' AND can_create_books THEN clock_timestamp() ELSE c.updated_at END`

// Rotate serializes refreshes on the connection before checking whether the
// token was consumed. The second statement sees any concurrent rotation that
// committed while waiting for the lock, including a rotation to a newer token.
func (s Reader) Rotate(ctx context.Context, clientID string, digest [32]byte, pair oauth.Pair) (string, error) {
	if !core.ValidID(clientID) {
		return "", unauthenticated()
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return "", diagnostic.At("session", "begin token rotation", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id string
	err = tx.QueryRow(ctx, `SELECT c.id::text FROM tp_ai_connections c
		JOIN tp_oauth_tokens t ON t.connection_id = c.id
		WHERE t.token_hash = $1 AND t.kind = 'refresh' AND c.client_id = $2
		AND c.scope = $3 AND c.expires_at > clock_timestamp() FOR UPDATE OF c`,
		digest[:], clientID, offlineScope).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", unauthenticated()
	}
	if err != nil {
		return "", diagnostic.At("session", "lock refresh grant", err)
	}
	tag, err := tx.Exec(ctx, `UPDATE tp_oauth_tokens SET used_at = clock_timestamp()
		WHERE connection_id = $1 AND token_hash = $2 AND used_at IS NULL AND expires_at > clock_timestamp()`,
		id, digest[:])
	if err != nil {
		return "", diagnostic.At("session", "consume refresh token", err)
	}
	if tag.RowsAffected() != 1 {
		return "", rejectRefresh(ctx, tx, id, digest)
	}
	_, err = tx.Exec(ctx, `UPDATE tp_ai_connections c SET `+normalizeGrant+`, expires_at = now() + $2 * interval '1 second'
		WHERE id = $1`, id, refreshSeconds)
	if err != nil {
		return "", diagnostic.At("session", "renew refresh grant", err)
	}
	return issueTokens(ctx, tx, id, offlineScope, pair)
}

// A replay revokes every descendant. Commit revocation even though the caller
// receives an authentication failure. Expiry alone is not evidence of replay.
func rejectRefresh(ctx context.Context, tx pgx.Tx, id string, digest [32]byte) error {
	_, err := tx.Exec(ctx, `DELETE FROM tp_ai_connections c USING tp_oauth_tokens t
		WHERE c.id = $1 AND t.connection_id = c.id AND t.token_hash = $2 AND t.used_at IS NOT NULL`, id, digest[:])
	if err != nil {
		return diagnostic.At("session", "revoke replayed grant", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return diagnostic.At("session", "commit replay revocation", err)
	}
	return unauthenticated()
}

// RevokeToken revokes the matching client's entire grant. Unknown tokens and
// tokens belonging to other clients have the same response as a successful revocation.
func (s Reader) RevokeToken(ctx context.Context, clientID string, digest [32]byte) error {
	if !core.ValidID(clientID) {
		return nil
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM tp_ai_connections c USING tp_oauth_tokens t
		WHERE t.connection_id = c.id AND t.token_hash = $1 AND c.client_id = $2`, digest[:], clientID)
	return diagnostic.At("session", "revoke client grant", err)
}

// ResolveToken reads the current scope on every use. Activity does not slide
// token expiry or change the version of the owner's editable settings.
func (s Reader) ResolveToken(ctx context.Context, digest [32]byte) (core.Actor, error) {
	var user core.User
	var grant core.Connection
	var id string
	err := s.pool.QueryRow(ctx, `UPDATE tp_ai_connections c SET `+normalizeGrant+`, last_used_at = clock_timestamp()
		FROM tp_oauth_tokens t, tp_users u, tp_oauth_clients p
		WHERE t.token_hash = $1 AND t.kind = 'access' AND t.expires_at > clock_timestamp()
			AND t.connection_id = c.id AND c.expires_at > clock_timestamp()
			AND c.user_id = u.id AND c.client_id = p.id
		RETURNING u.id::text, u.display_name, u.avatar_url, c.id::text, p.client_name, c.book_ids::text[],
			c.access = 'write', c.can_create_books, c.hold_changes`, digest[:]).Scan(
		&user.ID, &user.DisplayName, &user.AvatarURL, &id, &grant.ClientName, &grant.BookIDs,
		&grant.Write, &grant.CanCreateBooks, &grant.HoldChanges)
	if errors.Is(err, pgx.ErrNoRows) {
		return core.Actor{}, unauthenticated()
	}
	if err != nil {
		return core.Actor{}, diagnostic.At("session", "resolve access token", err)
	}
	return core.Actor{UserID: user.ID, Account: &user, Via: core.MCP, AIConnectionID: id, Connection: &grant}, nil
}
