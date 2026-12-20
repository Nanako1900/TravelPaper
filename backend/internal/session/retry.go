package session

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/jackc/pgx/v5"
)

type proof struct {
	enabled                    bool
	scope, key, request, token [32]byte
}

// Before login there is no user. The key identifies the original attempt,
// and a matching live cookie, never the key alone, proves its ownership.
// Logout is scoped to the original cookie even after its row is removed.
func retry(ctx context.Context, tx pgx.Tx, key, scope, request, token string) (proof, bool, error) {
	p := proof{enabled: key != "", scope: sha256.Sum256([]byte(scope)), key: sha256.Sum256([]byte(key)), request: sha256.Sum256([]byte(request)), token: sha256.Sum256([]byte(token))}
	if !p.enabled {
		return p, false, nil
	}
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(
 'tp-session:'||encode($1,'hex')||encode($2,'hex'),0))`, p.scope[:], p.key[:])
	if err != nil {
		return p, false, diagnostic.At("session", "lock retry", err)
	}
	var prev, owner []byte
	err = tx.QueryRow(ctx, `SELECT request_hash,token_hash FROM tp_session_replays
 WHERE scope_hash=$1 AND key_hash=$2 AND expires_at>clock_timestamp()`, p.scope[:], p.key[:]).Scan(&prev, &owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, false, nil
	}
	if err != nil {
		return p, false, diagnostic.At("session", "read retry", err)
	}
	if !hmac.Equal(prev, p.request[:]) {
		return p, false, core.Rule("idempotency_key_reused")
	}
	if token == "" || !hmac.Equal(owner, p.token[:]) {
		return p, false, unauthenticated()
	}
	return p, true, nil
}

func (p proof) save(ctx context.Context, tx pgx.Tx) error {
	if !p.enabled {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO tp_session_replays(scope_hash,key_hash,request_hash,token_hash,expires_at)
 VALUES($1,$2,$3,$4,clock_timestamp()+interval '24 hours') ON CONFLICT (scope_hash,key_hash)
 DO UPDATE SET request_hash=excluded.request_hash,token_hash=excluded.token_hash,expires_at=excluded.expires_at`,
		p.scope[:], p.key[:], p.request[:], p.token[:])
	return diagnostic.At("session", "save retry", err)
}
