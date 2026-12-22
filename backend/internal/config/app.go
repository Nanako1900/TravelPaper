package config

import (
	"errors"
	"regexp"
	"strings"
)

// App contains independently optional native login and universal link settings.
type App struct {
	Redirects     []string
	AssociationID string
}

// RFC 8252 §7.1: reverse-domain private scheme, one slash and no authority.
// Match the original bytes, including case, rather than normalizing a URL.
var (
	appIDPrefix = regexp.MustCompile(`^[A-Z0-9]{10}$`)
	bundleID    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*(\.[A-Za-z0-9-]+)+$`)
)

func (c *Config) app(get func(string) string) error {
	uris := get("APP_REDIRECT_URIS")
	prefix, bundle := get("IOS_APP_ID_PREFIX"), get("IOS_BUNDLE_ID")
	if uris == "" && prefix == "" && bundle == "" {
		return nil
	}
	app := new(App)
	if prefix != "" || bundle != "" {
		if !appIDPrefix.MatchString(prefix) || len(bundle) > 255 || !bundleID.MatchString(bundle) {
			return errors.New("IOS_APP_ID_PREFIX and IOS_BUNDLE_ID must form a valid application identifier")
		}
		app.AssociationID = prefix + "." + bundle
	}
	if uris != "" {
		seen := make(map[string]bool)
		for uri := range strings.SplitSeq(uris, ",") {
			id, ok := strings.CutSuffix(uri, ":/login/callback")
			if !ok || len(uri) > 512 || !bundleID.MatchString(id) || seen[uri] {
				return errors.New("APP_REDIRECT_URIS must list distinct <BundleID>:/login/callback URIs separated by commas")
			}
			seen[uri] = true
			app.Redirects = append(app.Redirects, uri)
		}
	}
	c.App = app
	return nil
}
