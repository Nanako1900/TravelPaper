// Package account defines the login provider boundary. Only the resulting
// profile crosses it. Provider access and refresh tokens never do.
package account

import "context"

// Profile is normalized by the provider. Subject is an opaque value.
type Profile struct {
	Provider, Subject, Name string
	Picture                 *string
	// Use a provider's fallback name only when creating a new account.
	NameIsFallback bool
}

// Provider accepts a browser authorization code or a local development
// name. Development mode does not support redirection.
type Provider interface {
	Start(state, challenge string) (string, error)
	Identify(ctx context.Context, credential, verifier string) (Profile, error)
}

// Attempt is single-use. Both random values are hashed before storage.
type Attempt struct {
	StateHash, BrowserHash [32]byte
	Verifier, ReturnTo     string
	App                    *AppRequest
}

// Store owns session lifetime, including replay checks. A replay can
// reuse only a cookie supplied by the caller. No raw cookie is persisted.
type Store interface {
	Begin(ctx context.Context, attempt Attempt) error
	Consume(ctx context.Context, state, browser [32]byte) (Attempt, error)
	Issue(ctx context.Context, profile Profile, key, previous string) (string, error)
	Revoke(ctx context.Context, token, csrf, key string) error
}
