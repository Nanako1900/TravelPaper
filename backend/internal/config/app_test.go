package config

import (
	"slices"
	"strings"
	"testing"
)

func TestNativeLoginAndAssociationOptInIndependently(t *testing.T) {
	env := validEnv()
	cfg, err := load(env)
	if err != nil || cfg.App != nil {
		t.Fatal("native features must default off")
	}
	const first = "org.example.App:/login/callback"
	const second = "org.example.App-Debug:/login/callback"
	env["APP_REDIRECT_URIS"] = first + "," + second
	cfg, err = load(env)
	if err != nil || cfg.App == nil || !slices.Equal(cfg.App.Redirects, []string{first, second}) || cfg.App.AssociationID != "" {
		t.Fatal("expected two exact login URIs without an association")
	}
	env["IOS_APP_ID_PREFIX"], env["IOS_BUNDLE_ID"] = "XXXXXXXXXX", "org.example.App"
	for _, login := range []bool{true, false} {
		if !login {
			delete(env, "APP_REDIRECT_URIS")
		}
		cfg, err = load(env)
		if err != nil || cfg.App == nil || cfg.App.AssociationID != "XXXXXXXXXX.org.example.App" || (len(cfg.App.Redirects) > 0) != login {
			t.Fatal("association changed login policy or application identifier")
		}
	}
}

func TestNativeSettingsFailClosedWithoutEchoingConfiguration(t *testing.T) {
	const uri = "org.example.app:/login/callback"
	const invalidRedirects = "APP_REDIRECT_URIS must list distinct <BundleID>:/login/callback URIs separated by commas"
	const invalidID = "IOS_APP_ID_PREFIX and IOS_BUNDLE_ID must form a valid application identifier"
	check := func(key, bad, want string) {
		t.Helper()
		env := validEnv()
		env["APP_REDIRECT_URIS"], env["IOS_APP_ID_PREFIX"], env["IOS_BUNDLE_ID"] = uri, "XXXXXXXXXX", "org.example.app"
		env[key] = bad
		cfg, err := load(env)
		if err == nil || err.Error() != want || cfg != (Config{}) {
			t.Errorf("invalid %s must fail with %q and an empty config", key, want)
		}
	}
	for _, bad := range []string{
		"app:/login/callback", "org.example.app://login/callback", "https://example.org/login/callback",
		"org.example.app:/login", "org.example.app:/login/%63allback", uri + "?code=x", uri + "#", uri + "/",
		" " + uri, uri + ",", uri + "," + uri, uri + ", " + uri, "1" + uri, "org..app:/login/callback",
		"org.ex_ample:/login/callback", strings.Repeat("x", 512) + uri,
	} {
		check("APP_REDIRECT_URIS", bad, invalidRedirects)
	}
	for _, bad := range []string{"", "X", "XXXX-XXXXX", "xxxx000000", "XXXXXXXXXXX"} {
		check("IOS_APP_ID_PREFIX", bad, invalidID)
	}
	for _, bad := range []string{"", "app", "org.example.*", "org..example", "org.example.app/other", strings.Repeat("x", 255) + ".example"} {
		check("IOS_BUNDLE_ID", bad, invalidID)
	}
}
