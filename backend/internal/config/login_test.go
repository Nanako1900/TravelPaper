package config

import (
	"crypto/rand"
	"maps"
	"testing"
)

func TestNanakoRequiresConfiguredOriginsAndCredentials(t *testing.T) {
	env := validEnv()
	env["AUTH_MODE"], env["ENVIRONMENT"] = "nanako", "production"
	env["PUBLIC_URL"] = "https://example.org"
	env["NANAKO_CLIENT_ID"], env["NANAKO_CLIENT_SECRET"] = rand.Text(), rand.Text()+"="
	cfg, err := load(env)
	if err != nil || cfg.PublicURL != env["PUBLIC_URL"] || cfg.NanakoBaseURL != "https://api.nanako.org" ||
		cfg.NanakoClientID != env["NANAKO_CLIENT_ID"] || cfg.NanakoClientSecret != env["NANAKO_CLIENT_SECRET"] {
		t.Fatal("incomplete default provider config")
	}
	const site = "PUBLIC_URL must be a valid site origin"
	const provider = "NANAKO_BASE_URL must be a valid provider origin"
	for _, tc := range []struct{ key, value, want string }{
		{"AUTH_MODE", "oidc", "AUTH_MODE must be dev or nanako"},
		{"PUBLIC_URL", "", site}, {"PUBLIC_URL", "https://example.org/", site}, {"PUBLIC_URL", "https://example.org:0", site},
		{"PUBLIC_URL", "http://example.org", site}, {"PUBLIC_URL", "http://127.0.0.1", site},
		{"PUBLIC_URL", "https://example.org?", site}, {"PUBLIC_URL", "https://example.org#x", site},
		{"PUBLIC_URL", "https://example.org/site", site}, {"PUBLIC_URL", "https://example.org:65536", site},
		{"NANAKO_CLIENT_ID", "", "NANAKO_CLIENT_ID is required"}, {"NANAKO_CLIENT_SECRET", "", "NANAKO_CLIENT_SECRET is required"},
		{"NANAKO_CLIENT_SECRET", " ", "NANAKO_CLIENT_SECRET is required"},
		{"NANAKO_BASE_URL", "http://127.0.0.1", provider}, {"NANAKO_BASE_URL", "https://example.org/other", provider},
		{"NANAKO_BASE_URL", "https://example.org?a", provider}, {"NANAKO_BASE_URL", "https://" + rand.Text() + "@example.org", provider},
	} {
		input := maps.Clone(env)
		input[tc.key] = tc.value
		got, e := load(input)
		if e == nil || e.Error() != tc.want || got != (Config{}) {
			t.Errorf("wrong startup rejection changing %s (want %q)", tc.key, tc.want)
		}
	}
	env["ENVIRONMENT"] = "test"
	env["NANAKO_BASE_URL"] = "http://127.0.0.1:18080"
	cfg, err = load(env)
	if err != nil || cfg.NanakoBaseURL != env["NANAKO_BASE_URL"] {
		t.Fatal("test loopback provider not configured")
	}
}

func TestDevelopmentSiteIsLocal(t *testing.T) {
	env := validEnv()
	c, err := load(env)
	if err != nil || c.PublicURL != "http://127.0.0.1:8080" {
		t.Fatal("development default must use loopback listener")
	}
	env["PUBLIC_URL"] = "https://example.org"
	if _, err = load(env); err == nil || err.Error() != "PUBLIC_URL must be a valid site origin" {
		t.Fatal("external development site allowed")
	}
}
