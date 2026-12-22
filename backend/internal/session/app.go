package session

import (
	"context"
	"crypto/sha256"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/pkce"
	"github.com/jackc/pgx/v5"
)

func validAppToken(raw string) bool {
	value, ok := strings.CutPrefix(raw, account.AppTokenPrefix)
	// The random suffix uses the same canonical 32-byte encoding as S256.
	return ok && pkce.ValidChallenge(value)
}

// ResolveApp renews only live native credentials. Concurrent requests
// cannot move the last-use timestamp or the sliding expiry backwards.
func (s Reader) ResolveApp(ctx context.Context, raw string) (Principal, error) {
	if !validAppToken(raw) {
		return Principal{}, unauthenticated()
	}
	hash := sha256.Sum256([]byte(raw))
	var p Principal
	err := s.pool.QueryRow(ctx, `UPDATE tp_app_sessions s
		SET last_used_at = greatest(s.last_used_at,statement_timestamp()),
			expires_at = greatest(s.last_used_at,statement_timestamp()) + interval '720 hours'
		FROM tp_users u WHERE u.id = s.user_id AND s.token_hash = $1 AND s.expires_at > clock_timestamp()
		RETURNING u.id::text,u.display_name,u.avatar_url,s.id::text`,
		hash[:]).Scan(&p.User.ID, &p.User.DisplayName, &p.User.AvatarURL, &p.AppSessionID)
	if err = credential("resolve app session", err); err != nil {
		return Principal{}, err
	}
	p.Actor = core.Actor{UserID: p.User.ID, Via: core.Web, Account: &p.User}
	p.SessionHash = sessionHash("app", raw)
	return p, nil
}

// AppSessions lists the owner's live devices without exposing any digests.
func (s Reader) AppSessions(ctx context.Context, userID string) ([]account.AppSession, error) {
	if !core.ValidID(userID) {
		return nil, unauthenticated()
	}
	rows, err := s.pool.Query(ctx, `SELECT id::text,client,device_name,created_at,last_used_at,expires_at
		FROM tp_app_sessions WHERE user_id = $1 AND expires_at > clock_timestamp()
		ORDER BY created_at DESC,id DESC`, userID)
	if err != nil {
		return nil, diagnostic.At("session", "list app sessions", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (account.AppSession, error) {
		var a account.AppSession
		scanErr := row.Scan(&a.ID, &a.Client, &a.DeviceName, &a.CreatedAt, &a.LastUsedAt, &a.ExpiresAt)
		a.CreatedAt, a.LastUsedAt, a.ExpiresAt = a.CreatedAt.UTC(), a.LastUsedAt.UTC(), a.ExpiresAt.UTC()
		return a, scanErr
	})
	return result("read app sessions", items, err)
}

// RevokeApp removes one live device by its public ID, checking ownership
// in the same statement. Unknown and inaccessible devices look identical.
func (s Reader) RevokeApp(ctx context.Context, userID, sessionID string) error {
	if !core.ValidID(userID) || !core.ValidID(sessionID) {
		return &core.Error{Code: core.NotFound}
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM tp_app_sessions
		WHERE user_id = $1 AND id = $2 AND expires_at > clock_timestamp()`, userID, sessionID)
	if err != nil {
		return diagnostic.At("session", "revoke app session", err)
	}
	if tag.RowsAffected() == 0 {
		return &core.Error{Code: core.NotFound}
	}
	return nil
}

// LogoutApp accepts a retry only for the original App token and key.
// Its proof namespace cannot authenticate a browser logout.
func (s Reader) LogoutApp(ctx context.Context, raw, key string) error {
	if !validAppToken(raw) {
		return unauthenticated()
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return diagnostic.At("session", "begin app logout", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	ref, match, err := retry(ctx, tx, key, "app-logout\x00"+raw, "app-logout", raw)
	if err != nil {
		return err
	}
	if !match {
		tag, deleteErr := tx.Exec(ctx, `DELETE FROM tp_app_sessions
			WHERE token_hash = $1 AND expires_at > clock_timestamp()`, ref.token[:])
		if err = requireOne("logout app session", tag, deleteErr); err != nil {
			return err
		}
		if err = ref.save(ctx, tx); err != nil {
			return err
		}
	}
	return diagnostic.At("session", "commit app logout", tx.Commit(ctx))
}
