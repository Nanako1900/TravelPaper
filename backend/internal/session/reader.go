// Package session resolves local web sessions without exposing bearer values
// to the domain handlers or logs.
package session

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Cookie identifies the local, opaque session cookie.
const Cookie = "tp_session"

// Principal exists at the transport boundary only. Pass Actor to the core.
type Principal struct {
	Actor core.Actor
	User  core.User
	CSRF  string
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

// Resolve is the production entry point. Missing, invalid and expired
// credentials all produce the same response.
func (s Reader) Resolve(req *http.Request) (Principal, error) {
	cookies := req.CookiesNamed(Cookie)
	if len(cookies) != 1 || cookies[0].Value == "" || len(cookies[0].Value) > 256 {
		return Principal{}, &core.Error{Code: core.Unauthenticated}
	}
	raw := cookies[0].Value
	digest := sha256.Sum256([]byte(raw))
	var p Principal
	err := s.pool.QueryRow(req.Context(), `UPDATE tp_sessions s
 SET expires_at=clock_timestamp()+interval '720 hours'
 FROM tp_users u WHERE u.id=s.user_id AND s.token_hash=$1 AND s.expires_at>clock_timestamp()
 RETURNING u.id::text, u.display_name, u.avatar_url`, digest[:]).Scan(&p.User.ID, &p.User.DisplayName, &p.User.AvatarURL)
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, &core.Error{Code: core.Unauthenticated}
	}
	if err != nil {
		return Principal{}, diagnostic.At("session", "resolve account", err)
	}
	p.Actor = core.Actor{UserID: p.User.ID, Via: core.Web, Account: &p.User}
	p.CSRF = CSRF(s.secret, raw)
	return p, nil
}
