package session

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/jackc/pgx/v5"
)

var _ account.Store = Reader{}

// Begin binds the single-use authorization state to this browser.
func (s Reader) Begin(ctx context.Context, a account.Attempt) error {
	if err := s.protect(&a, true); err != nil {
		return diagnostic.At("session", "protect login attempt", err)
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO tp_login_states(state_hash,browser_hash,verifier,return_to,expires_at)
 VALUES ($1,$2,$3,$4,clock_timestamp()+interval '10 minutes')`, a.StateHash[:], a.BrowserHash[:], a.Verifier, a.ReturnTo)
	return diagnostic.At("session", "begin login", err)
}

// Consume deletes the matching state before the provider is contacted.
// A failed token exchange cannot lead to a second use of the code.
func (s Reader) Consume(ctx context.Context, state, browser [32]byte) (account.Attempt, error) {
	a := account.Attempt{StateHash: state, BrowserHash: browser}
	err := s.pool.QueryRow(ctx, `DELETE FROM tp_login_states WHERE state_hash=$1 AND browser_hash=$2
 AND expires_at>clock_timestamp() RETURNING verifier,return_to`, state[:], browser[:]).Scan(&a.Verifier, &a.ReturnTo)
	if errors.Is(err, pgx.ErrNoRows) {
		return account.Attempt{}, unauthenticated()
	}
	if err != nil {
		return account.Attempt{}, diagnostic.At("session", "consume login", err)
	}
	if err = s.protect(&a, false); err != nil {
		return account.Attempt{}, diagnostic.At("session", "read protected login attempt", err)
	}
	return a, nil
}

func unauthenticated() error { return &core.Error{Code: core.Unauthenticated} }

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
		if updateErr != nil {
			return "", diagnostic.At("session", "renew login retry", updateErr)
		}
		if tag.RowsAffected() != 1 {
			return "", unauthenticated()
		}
		if err = tx.Commit(ctx); err != nil {
			return "", diagnostic.At("session", "commit login retry", err)
		}
		return previous, nil
	}
	id, err := saveAccount(ctx, tx, p)
	if err != nil {
		return "", err
	}
	var entropy [32]byte
	rand.Read(entropy[:])
	raw := base64.RawURLEncoding.EncodeToString(entropy[:])
	ref.token = sha256.Sum256([]byte(raw))
	_, err = tx.Exec(ctx, `INSERT INTO tp_sessions(token_hash,user_id,expires_at)
 VALUES($1,$2,clock_timestamp()+interval '720 hours')`, ref.token[:], id)
	if err != nil {
		return "", diagnostic.At("session", "save session", err)
	}
	if err = ref.save(ctx, tx); err != nil {
		return "", err
	}
	if err = tx.Commit(ctx); err != nil {
		return "", diagnostic.At("session", "commit session", err)
	}
	return raw, nil
}

func saveAccount(ctx context.Context, tx pgx.Tx, p account.Profile) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `INSERT INTO tp_users(id,provider,subject,display_name,avatar_url)
 VALUES($1,$2,$3,$4,$5) ON CONFLICT(provider,subject) DO UPDATE
 SET display_name=CASE WHEN $6 THEN tp_users.display_name ELSE excluded.display_name END,
     avatar_url=excluded.avatar_url,updated_at=now()
 RETURNING id::text`, core.NewID(), p.Provider, p.Subject, p.Name, p.Picture, p.NameIsFallback).Scan(&id)
	return id, diagnostic.At("session", "save account", err)
}

// DevelopmentAccount uses the same identity key as a subsequent dev login
// without manufacturing a browser session or accepting a Nanako identity.
func (s Reader) DevelopmentAccount(ctx context.Context, p account.Profile) (core.Actor, error) {
	if p.Provider != "dev" || p.Subject == "" || p.Subject != p.Name || p.Picture != nil {
		return core.Actor{}, &core.Error{Code: core.Forbidden}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return core.Actor{}, diagnostic.At("session", "begin example account", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id, err := saveAccount(ctx, tx, p)
	if err != nil {
		return core.Actor{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return core.Actor{}, diagnostic.At("session", "commit example account", err)
	}
	return core.Actor{Via: core.Web, UserID: id, Account: &core.User{ID: id, DisplayName: p.Name}}, nil
}

// Revoke verifies CSRF even for an otherwise successful idempotent retry.
func (s Reader) Revoke(ctx context.Context, token, csrf, key string) error {
	if token == "" {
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
		if deleteErr != nil {
			return diagnostic.At("session", "revoke session", deleteErr)
		}
		if tag.RowsAffected() != 1 {
			return unauthenticated()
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
