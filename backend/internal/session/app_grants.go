package session

import (
	"context"
	"crypto/sha256"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/pkce"
	"github.com/jackc/pgx/v5"
)

var _ account.AppCodes = Reader{}

// SaveAppCode binds the verified account to the original App request.
// Neither the App state nor the upstream credentials are needed again.
func (s Reader) SaveAppCode(ctx context.Context, p account.Profile, a account.AppRequest) (string, error) {
	if p.Provider == "" || p.Subject == "" || a.Client != "ios" || a.RedirectURI == "" || !pkce.ValidChallenge(a.Challenge) {
		return "", unauthenticated()
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", diagnostic.At("session", "begin app authorization", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id, err := saveAccount(ctx, tx, p)
	if err != nil {
		return "", err
	}
	raw := core.RandomToken()
	hash := sha256.Sum256([]byte(raw))
	_, err = tx.Exec(ctx, `INSERT INTO tp_app_codes(code_hash,user_id,client,redirect_uri,challenge,expires_at)
		VALUES($1,$2,$3,$4,$5,clock_timestamp()+interval '2 minutes')`,
		hash[:], id, a.Client, a.RedirectURI, a.Challenge)
	if err != nil {
		return "", diagnostic.At("session", "save app code", err)
	}
	return result("commit app authorization", raw, tx.Commit(ctx))
}

func newAppToken() (string, [32]byte) {
	raw := account.AppTokenPrefix + core.RandomToken()
	return raw, sha256.Sum256([]byte(raw))
}

// ExchangeApp consumes the code only if all bindings still match. A failed
// session insert rolls back consumption so no credential is lost or leaked.
func (s Reader) ExchangeApp(ctx context.Context, e account.AppExchange) (string, error) {
	if e.Client != "ios" || !pkce.ValidChallenge(e.Challenge) || len(e.Redirects) == 0 {
		return "", unauthenticated()
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return "", diagnostic.At("session", "begin app exchange", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	raw, hash := newAppToken()
	tag, err := tx.Exec(ctx, `WITH redeemed AS (
		DELETE FROM tp_app_codes WHERE code_hash = $1 AND client = $2 AND challenge = $3
			AND redirect_uri = ANY($4::text[]) AND expires_at > clock_timestamp()
		RETURNING user_id, client, code_hash, challenge
	)
	INSERT INTO tp_app_sessions(id,token_hash,user_id,client,device_name,source_code_hash,source_challenge,expires_at)
	SELECT $5,$6,user_id,client,$7,code_hash,challenge,now()+interval '720 hours' FROM redeemed`,
		e.CodeHash[:], e.Client, e.Challenge, e.Redirects, core.NewID(), hash[:], e.DeviceName)
	if err != nil {
		return "", diagnostic.At("session", "exchange app code", err)
	}
	if tag.RowsAffected() == 0 {
		return "", rejectAppCode(ctx, tx, e)
	}
	return result("commit app exchange", raw, tx.Commit(ctx))
}

// Use a new statement snapshot to see a concurrent winner. Only a proven
// replay can revoke its session, even after the original code has expired.
func rejectAppCode(ctx context.Context, tx pgx.Tx, e account.AppExchange) error {
	_, err := tx.Exec(ctx, `DELETE FROM tp_app_sessions
		WHERE source_code_hash = $1 AND client = $2 AND source_challenge = $3`,
		e.CodeHash[:], e.Client, e.Challenge)
	if err != nil {
		return diagnostic.At("session", "revoke replayed app code", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return diagnostic.At("session", "commit app replay revocation", err)
	}
	return unauthenticated()
}

// IssueDevApp accepts only a normalized local development profile.
func (s Reader) IssueDevApp(ctx context.Context, p account.Profile, deviceName string) (string, error) {
	if !developmentProfile(p) {
		return "", &core.Error{Code: core.Forbidden}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", diagnostic.At("session", "begin dev app login", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id, err := saveAccount(ctx, tx, p)
	if err != nil {
		return "", err
	}
	raw, hash := newAppToken()
	_, err = tx.Exec(ctx, `INSERT INTO tp_app_sessions(id,token_hash,user_id,client,device_name,expires_at)
		VALUES($1,$2,$3,'ios',$4,now()+interval '720 hours')`, core.NewID(), hash[:], id, deviceName)
	if err != nil {
		return "", diagnostic.At("session", "save dev app session", err)
	}
	return result("commit dev app login", raw, tx.Commit(ctx))
}
