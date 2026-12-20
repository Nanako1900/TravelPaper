package main

import (
	"bytes"
	"crypto/rand"
	"strings"
	"testing"
)

func TestSeedForbidsRealProviderBeforeOpeningDatabase(t *testing.T) {
	env := map[string]string{"AUTH_MODE": "nanako", "ENVIRONMENT": "test", "SESSION_SECRET": rand.Text() + rand.Text(),
		"DATABASE_URL": "postgres://localhost/travelpaper", "PUBLIC_URL": "https://example.invalid",
		"NANAKO_CLIENT_ID": rand.Text(), "NANAKO_CLIENT_SECRET": rand.Text()}
	var out bytes.Buffer
	if code := run(t.Context(), []string{"seed"}, func(k string) string { return env[k] }, &out); code != 1 || !strings.Contains(out.String(), "seed requires AUTH_MODE=dev") {
		t.Error("seed accepted real provider or attempted to open database")
	}
	for _, key := range []string{"NANAKO_CLIENT_ID", "NANAKO_CLIENT_SECRET", "SESSION_SECRET", "DATABASE_URL"} {
		if strings.Contains(out.String(), env[key]) {
			t.Errorf("printed %s", key)
		}
	}
}
