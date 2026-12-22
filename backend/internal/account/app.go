package account

import (
	"context"
	"time"
)

// AppTokenPrefix contains a dot, outside the random base64url alphabet used
// by browser cookies and AI credentials. It selects a store, never an actor.
const AppTokenPrefix = "tpapp."

// AppRequest is private to the original browser-bound login attempt. None
// of these values is forwarded to the upstream provider.
type AppRequest struct {
	Client, Challenge, RedirectURI, State string
}

// AppCodes issues a short-lived code after successful upstream identification.
type AppCodes interface {
	SaveAppCode(context.Context, Profile, AppRequest) (string, error)
}

// AppExchange contains a digest and a derived S256 challenge. Redirects is
// the server's current allowlist, never supplied by the caller.
type AppExchange struct {
	CodeHash                      [32]byte
	Client, Challenge, DeviceName string
	Redirects                     []string
}

// AppSession is the safe account-management projection, without credentials.
type AppSession struct {
	ID, Client, DeviceName           string
	CreatedAt, LastUsedAt, ExpiresAt time.Time
}
