package identity

import (
	"context"
	"net/url"
	"regexp"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/pkce"
)

var appState = regexp.MustCompile(`^[!-~]{1,512}$`)

// Login accepts either a web return path or a complete native login request.
// Never turn a malformed native request into a web login.
func (f Flow) Login(ctx context.Context, q url.Values) (location, browser string, err error) {
	if len(q) == 0 {
		return f.Begin(ctx, "")
	}
	if q.Has("return_to") {
		if len(q) != 1 || len(q["return_to"]) != 1 || q.Get("return_to") == "" {
			return "", "", core.Invalid("return_to")
		}
		return f.Begin(ctx, q.Get("return_to"))
	}
	fields := [...]string{"client", "code_challenge", "code_challenge_method", "redirect_uri", "state"}
	for _, key := range fields {
		if len(q[key]) != 1 || q.Get(key) == "" {
			return "", "", core.Invalid(key)
		}
	}
	if len(q) != len(fields) {
		return "", "", core.Invalid("query")
	}
	if q.Get("code_challenge_method") != "S256" {
		return "", "", core.Invalid("code_challenge_method")
	}
	app := account.AppRequest{
		Client: q.Get("client"), Challenge: q.Get("code_challenge"),
		RedirectURI: q.Get("redirect_uri"), State: q.Get("state"),
	}
	if err = f.validateApp(app); err != nil {
		return "", "", err
	}
	return f.begin(ctx, account.Attempt{App: &app})
}

func (f Flow) validateApp(app account.AppRequest) error {
	switch {
	case app.Client != "ios":
		return core.Invalid("client")
	case !pkce.ValidChallenge(app.Challenge):
		return core.Invalid("code_challenge")
	case f.AppCodes == nil || !slices.Contains(f.AppRedirects, app.RedirectURI):
		return core.Invalid("redirect_uri")
	case !appState.MatchString(app.State):
		return core.Invalid("state")
	}
	return nil
}

// Recheck the current allowlist even on denial. A pending login can outlive
// the registration of its callback address.
func (f Flow) validAttempt(a account.Attempt) bool {
	if !pkce.ValidVerifier(a.Verifier) {
		return false
	}
	if a.App != nil {
		return a.ReturnTo == "" && f.validateApp(*a.App) == nil
	}
	return localPath(a.ReturnTo)
}

func appLocation(app *account.AppRequest, key, value string) string {
	// Configuration restricts redirects to <BundleID>:/login/callback.
	// Preserve the exact scheme spelling and single slash.
	q := url.Values{key: {value}, "state": {app.State}}
	return app.RedirectURI + "?" + q.Encode()
}
