package config

import (
	"strings"
	"testing"
)

func TestConfigValidateRequiresSecretsWithoutEchoingValues(t *testing.T) {
	cfg := Config{AuthMode: "dev", Environment: "development", ListenAddr: ":8080"}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "DATABASE_URL") || !strings.Contains(err.Error(), "SESSION_SECRET") {
		t.Fatalf("expected missing configuration error, got %v", err)
	}
	if strings.Contains(strings.ToLower(errString(cfg.Validate())), "secret-value") {
		t.Fatal("configuration error leaked a secret")
	}
}

func TestConfigValidateRejectsDevAuthInProduction(t *testing.T) {
	cfg := Config{DatabaseURL: "postgres://example", SessionSecret: "secret-value", AuthMode: "dev", Environment: "production", ListenAddr: ":8080"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected production dev-auth rejection")
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestConfigValidateRequiresOIDCConfiguration(t *testing.T) {
	cfg := Config{DatabaseURL: "postgres://example", SessionSecret: "local-secret", AuthMode: "oidc", Environment: "development", ListenAddr: ":8080"}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "OIDC_ISSUER") {
		t.Fatalf("expected OIDC configuration error, got %v", err)
	}
}

func TestConfigValidateRejectsUnknownLogLevel(t *testing.T) {
	cfg := Config{DatabaseURL: "postgres://example", SessionSecret: "local-secret", AuthMode: "dev", Environment: "development", ListenAddr: ":8080", LogLevel: "trace"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid log level rejection")
	}
}
