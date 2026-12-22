// Package session resolves local web sessions without exposing bearer values
// to the domain handlers or logs.
package session

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Cookie identifies the local, opaque session cookie.
const Cookie = "tp_session"

// Principal exists at the transport boundary only. Pass Actor to the core.
type Principal struct {
	Actor        core.Actor
	User         core.User
	CSRF         string
	SessionHash  [32]byte
	AppSessionID string
}

// Reader uses only locally issued sessions, never provider access tokens.
type Reader struct {
	pool   *pgxpool.Pool
	secret string
}

// New keeps the pool and secret out of application handlers.
func New(pool *pgxpool.Pool, secret string) Reader { return Reader{pool: pool, secret: secret} }

// CSRF derives a session-specific proof, distinct from its lookup digest.
func CSRF(secret, token string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("csrf\x00" + token))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// CookieValue rejects duplicate cookies even when they have the same value.
func CookieValue(req *http.Request, name string) string {
	cookies := req.CookiesNamed(name)
	if len(cookies) != 1 || len(cookies[0].Value) > 256 {
		return ""
	}
	return cookies[0].Value
}

// Keep the download binding separate from both credential digests and CSRF.
func sessionHash(kind, raw string) [32]byte {
	return sha256.Sum256([]byte("travelpaper/session/v1\x00" + kind + "\x00" + raw))
}

func validCookieToken(raw string) bool {
	return raw != "" && !strings.HasPrefix(raw, account.AppTokenPrefix)
}

// Resolve is the production entry point. Invalid and expired credentials
// produce the same response as a missing cookie.
func (s Reader) Resolve(req *http.Request) (Principal, error) {
	raw := CookieValue(req, Cookie)
	if !validCookieToken(raw) {
		return Principal{}, unauthenticated()
	}
	digest := sha256.Sum256([]byte(raw))
	var p Principal
	err := s.pool.QueryRow(req.Context(), `UPDATE tp_sessions s
 SET expires_at=clock_timestamp()+interval '720 hours'
 FROM tp_users u WHERE u.id=s.user_id AND s.token_hash=$1 AND s.expires_at>clock_timestamp()
 RETURNING u.id::text, u.display_name, u.avatar_url`, digest[:]).Scan(&p.User.ID, &p.User.DisplayName, &p.User.AvatarURL)
	if err = credential("resolve account", err); err != nil {
		return Principal{}, err
	}
	p.Actor = core.Actor{UserID: p.User.ID, Via: core.Web, Account: &p.User}
	p.CSRF = CSRF(s.secret, raw)
	p.SessionHash = sessionHash("cookie", raw)
	return p, nil
}

func unauthenticated() error { return &core.Error{Code: core.Unauthenticated} }

// Missing and expired credentials are indistinguishable. Database errors
// retain their diagnostic context and must never masquerade as a bad login.
func credential(step string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return unauthenticated()
	}
	return diagnostic.At("session", step, err)
}

func requireOne(step string, tag pgconn.CommandTag, err error) error {
	if err == nil && tag.RowsAffected() != 1 {
		return unauthenticated()
	}
	return diagnostic.At("session", step, err)
}

// Never hand out a credential or partial result after a failed read or commit.
func result[T any](step string, value T, err error) (T, error) {
	if err != nil {
		var zero T
		return zero, diagnostic.At("session", step, err)
	}
	return value, nil
}
