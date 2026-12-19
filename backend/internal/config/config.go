package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config contains process configuration loaded from environment variables.
type Config struct {
	ListenAddr       string
	DatabaseURL      string
	SessionSecret    string
	AuthMode         string
	OIDCIssuer       string
	OIDCClientID     string
	OIDCClientSecret string
	Environment      string
	StaticDir        string
	LogLevel         string
	ShutdownTimeout  time.Duration
}

// Load reads and validates configuration from the process environment.
func Load() (Config, error) {
	cfg := Config{
		ListenAddr:       envOr("LISTEN_ADDR", ":8080"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		SessionSecret:    os.Getenv("SESSION_SECRET"),
		AuthMode:         envOr("AUTH_MODE", "dev"),
		OIDCIssuer:       os.Getenv("OIDC_ISSUER"),
		OIDCClientID:     os.Getenv("OIDC_CLIENT_ID"),
		OIDCClientSecret: os.Getenv("OIDC_CLIENT_SECRET"),
		Environment:      envOr("ENVIRONMENT", "development"),
		StaticDir:        os.Getenv("STATIC_DIR"),
		LogLevel:         envOr("LOG_LEVEL", "info"),
		ShutdownTimeout:  10 * time.Second,
	}
	if raw := os.Getenv("SHUTDOWN_TIMEOUT"); raw != "" {
		seconds, err := strconv.Atoi(raw)
		if err != nil || seconds < 1 || seconds > 300 {
			return Config{}, fmt.Errorf("SHUTDOWN_TIMEOUT must be an integer from 1 to 300")
		}
		cfg.ShutdownTimeout = time.Duration(seconds) * time.Second
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate checks configuration without exposing secret values.
func (c Config) Validate() error {
	var missing []string
	if strings.TrimSpace(c.DatabaseURL) == "" {
		missing = append(missing, "DATABASE_URL")
	}
	if strings.TrimSpace(c.SessionSecret) == "" {
		missing = append(missing, "SESSION_SECRET")
	}
	if c.AuthMode != "dev" && c.AuthMode != "oidc" {
		return fmt.Errorf("AUTH_MODE must be dev or oidc")
	}
	if c.AuthMode == "oidc" {
		if strings.TrimSpace(c.OIDCIssuer) == "" {
			missing = append(missing, "OIDC_ISSUER")
		}
		if strings.TrimSpace(c.OIDCClientID) == "" {
			missing = append(missing, "OIDC_CLIENT_ID")
		}
		if strings.TrimSpace(c.OIDCClientSecret) == "" {
			missing = append(missing, "OIDC_CLIENT_SECRET")
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required configuration: %s", strings.Join(missing, ", "))
	}
	if c.Environment == "production" && c.AuthMode == "dev" {
		return errors.New("AUTH_MODE=dev is not allowed in production")
	}
	if strings.TrimSpace(c.ListenAddr) == "" {
		return errors.New("LISTEN_ADDR must not be empty")
	}
	if c.LogLevel != "debug" && c.LogLevel != "info" && c.LogLevel != "warn" && c.LogLevel != "error" {
		return errors.New("LOG_LEVEL must be debug, info, warn, or error")
	}
	return nil
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
