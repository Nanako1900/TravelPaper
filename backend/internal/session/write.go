package session

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/jackc/pgx/v5"
)

var _ account.Store = Reader{}

const maxLoginStates = 1024

// Begin binds the single-use authorization state to this browser.
func (s Reader) Begin(ctx context.Context, a account.Attempt) error {
	if err := s.protect(&a, true); err != nil {
		return diagnostic.At("session", "protect login attempt", err)
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return diagnostic.At("session", "begin login", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Take a fresh snapshot after the lock. Web and App logins share the
	// same capacity even when different processes race for the last slot.
	if _, err = tx.Exec(ctx, "LOCK TABLE tp_login_states IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return diagnostic.At("session", "lock login attempts", err)
	}
	tag, err := tx.Exec(ctx, `WITH pending AS (
		SELECT FROM tp_login_states WHERE expires_at > statement_timestamp() LIMIT $5
	)
	INSERT INTO tp_login_states(state_hash,browser_hash,verifier,return_to,created_at,expires_at)
	SELECT $1,$2,$3,$4,statement_timestamp(),statement_timestamp()+interval '10 minutes'
	WHERE (SELECT count(*) FROM pending) < $5`, a.StateHash[:], a.BrowserHash[:], a.Verifier, a.ReturnTo, maxLoginStates)
	if err != nil {
		return diagnostic.At("session", "save login attempt", err)
	}
	if tag.RowsAffected() == 0 {
		return &core.Error{Code: core.RateLimited}
	}
	return diagnostic.At("session", "commit login attempt", tx.Commit(ctx))
}

// Consume deletes the matching state before the provider is contacted.
// A failed token exchange cannot lead to a second use of the code.
func (s Reader) Consume(ctx context.Context, state, browser [32]byte) (account.Attempt, error) {
	a := account.Attempt{StateHash: state, BrowserHash: browser}
	err := s.pool.QueryRow(ctx, `DELETE FROM tp_login_states WHERE state_hash=$1 AND browser_hash=$2
 AND expires_at>clock_timestamp() RETURNING verifier,return_to`, state[:], browser[:]).Scan(&a.Verifier, &a.ReturnTo)
	if err = credential("consume login", err); err != nil {
		return account.Attempt{}, err
	}
	err = s.protect(&a, false)
	return result("read protected login attempt", a, err)
}

// Issue always creates a fresh cookie except on a proved development retry.
func (s Reader) Issue(ctx context.Context, p account.Profile, key, previous string) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", diagnostic.At("session", "begin issue", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	ref, match, err := retry(ctx, tx, key, "dev", p.Provider+"\x00"+p.Subject, previous)
	if err != nil {
		return "", err
	}
	if match {
		tag, updateErr := tx.Exec(ctx, `UPDATE tp_sessions SET expires_at=clock_timestamp()+interval '720 hours'
 WHERE token_hash=$1 AND expires_at>clock_timestamp()`, ref.token[:])
		if err = requireOne("renew login retry", tag, updateErr); err != nil {
			return "", err
		}
		return result("commit login retry", previous, tx.Commit(ctx))
	}
	id, err := saveAccount(ctx, tx, p)
	if err != nil {
		return "", err
	}
	raw := core.RandomToken()
	ref.token = sha256.Sum256([]byte(raw))
	_, err = tx.Exec(ctx, `INSERT INTO tp_sessions(token_hash,user_id,expires_at)
 VALUES($1,$2,clock_timestamp()+interval '720 hours')`, ref.token[:], id)
	if err != nil {
		return "", diagnostic.At("session", "save session", err)
	}
	if err = ref.save(ctx, tx); err != nil {
		return "", err
	}
	return result("commit session", raw, tx.Commit(ctx))
}

type accountDB interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func saveAccount(ctx context.Context, db accountDB, p account.Profile) (string, error) {
	var id string
	err := db.QueryRow(ctx, `INSERT INTO tp_users(id,provider,subject,display_name,avatar_url)
 VALUES($1,$2,$3,$4,$5) ON CONFLICT(provider,subject) DO UPDATE
 SET display_name=CASE WHEN $6 THEN tp_users.display_name ELSE excluded.display_name END,
     avatar_url=excluded.avatar_url,updated_at=now()
 RETURNING id::text`, core.NewID(), p.Provider, p.Subject, p.Name, p.Picture, p.NameIsFallback).Scan(&id)
	return id, diagnostic.At("session", "save account", err)
}

func developmentProfile(p account.Profile) bool {
	return p.Provider == "dev" && p.Subject != "" && p.Subject == p.Name && p.Picture == nil
}

// DevelopmentAccount uses the same identity key as a subsequent dev login
// without manufacturing a browser session or accepting a Nanako identity.
func (s Reader) DevelopmentAccount(ctx context.Context, p account.Profile) (core.Actor, error) {
	if !developmentProfile(p) {
		return core.Actor{}, &core.Error{Code: core.Forbidden}
	}
	// The example account needs only the atomic upsert, not a session.
	id, err := saveAccount(ctx, s.pool, p)
	if err != nil {
		return core.Actor{}, err
	}
	return core.Actor{Via: core.Web, UserID: id, Account: &core.User{ID: id, DisplayName: p.Name}}, nil
}

// Revoke verifies CSRF even for an otherwise successful idempotent retry.
func (s Reader) Revoke(ctx context.Context, token, csrf, key string) error {
	if !validCookieToken(token) {
		return unauthenticated()
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return diagnostic.At("session", "begin logout", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	ref, match, err := retry(ctx, tx, key, "logout\x00"+token, "logout", token)
	if err != nil {
		return err
	}
	if !match {
		tag, deleteErr := tx.Exec(ctx, `DELETE FROM tp_sessions WHERE token_hash=$1 AND expires_at>clock_timestamp()`, ref.token[:])
		if err = requireOne("revoke session", tag, deleteErr); err != nil {
			return err
		}
	}
	// A failed proof rolls back the deletion and never saves a replay.
	if !hmac.Equal([]byte(csrf), []byte(CSRF(s.secret, token))) {
		return &core.Error{Code: core.Forbidden}
	}
	if !match {
		if err = ref.save(ctx, tx); err != nil {
			return err
		}
	}
	return diagnostic.At("session", "commit logout", tx.Commit(ctx))
}
