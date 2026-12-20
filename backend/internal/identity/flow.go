// Package identity handles browser login. Only a verified profile crosses
// the boundary between the upstream provider and the local session store.
package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/url"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
)

// Dev identifies a local user by the same name they use to join a book.
type Dev struct{}

// Start disables browser authorization in development mode.
func (Dev) Start(_, _ string) (string, error) {
	return "", &core.Error{Code: core.NotFound}
}

// Identify only accepts a development login, never an OAuth callback.
func (Dev) Identify(_ context.Context, credential, verifier string) (account.Profile, error) {
	if verifier != "" {
		return account.Profile{}, unauthorized()
	}
	name, err := members.Name(credential)
	if err != nil {
		return account.Profile{}, err
	}
	return account.Profile{Provider: "dev", Subject: name, Name: name}, nil
}

// Flow binds each authorization attempt to the initiating browser.
type Flow struct {
	Store    account.Store
	Provider account.Provider
}

// Begin returns the authorization URL and the value for a separate browser
// cookie. Neither the return path nor the cookie goes to the provider.
func (f Flow) Begin(ctx context.Context, returnTo string) (location, browser string, err error) {
	if returnTo == "" {
		returnTo = "/"
	}
	if !localPath(returnTo) {
		return "", "", core.Invalid("return_to")
	}
	state, browser, verifier := randomValue(), randomValue(), randomValue()
	challenge := sha256.Sum256([]byte(verifier))
	location, err = f.Provider.Start(state, base64.RawURLEncoding.EncodeToString(challenge[:]))
	if err != nil {
		return "", "", diagnostic.At("identity", "start authorization", err)
	}
	attempt := account.Attempt{
		StateHash:   sha256.Sum256([]byte(state)),
		BrowserHash: sha256.Sum256([]byte(browser)),
		Verifier:    verifier,
		ReturnTo:    returnTo,
	}
	if err = f.Store.Begin(ctx, attempt); err != nil {
		return "", "", diagnostic.At("identity", "save login attempt", err)
	}
	return location, browser, nil
}

func randomValue() string {
	var value [32]byte
	rand.Read(value[:])
	return base64.RawURLEncoding.EncodeToString(value[:])
}

// Callback consumes the state before acting on either a grant or a denial.
// A failed exchange must start a new flow, even if the response was lost.
func (f Flow) Callback(ctx context.Context, query url.Values, browser string) (location, token string, err error) {
	state := query.Get("state")
	if len(query["state"]) != 1 || !opaque(state, 512) || !opaque(browser, 256) {
		return "", "", unauthorized()
	}
	attempt, err := f.Store.Consume(ctx, sha256.Sum256([]byte(state)), sha256.Sum256([]byte(browser)))
	if err != nil {
		return "", "", diagnostic.At("identity", "consume login attempt", err)
	}
	if !validCallback(query) || !localPath(attempt.ReturnTo) || attempt.Verifier == "" {
		return "", "", unauthorized()
	}
	if providerError := query.Get("error"); providerError != "" {
		return loginFailurePath(providerError), "", nil
	}
	profile, err := f.Provider.Identify(ctx, query.Get("code"), attempt.Verifier)
	if err != nil {
		return "", "", diagnostic.At("identity", "identify account", err)
	}
	token, err = f.Store.Issue(ctx, profile, "", "")
	if err != nil {
		return "", "", diagnostic.At("identity", "issue session", err)
	}
	return attempt.ReturnTo, token, nil
}

// Only fixed codes may reach the browser's address bar. In particular do not
// copy the provider's description, arbitrary error text or the stored return path.
func loginFailurePath(code string) string {
	switch code {
	case "access_denied":
		return "/"
	case "server_error", "temporarily_unavailable":
		return "/?login_error=" + code
	default:
		return "/?login_error=authorization_failed"
	}
}

func unauthorized() error {
	return &core.Error{Code: core.Unauthenticated}
}
