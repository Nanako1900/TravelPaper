// Package config validates process settings before opening a listener.
package config

import (
	"errors"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/capacity"
	"github.com/Nanako1900/TravelPaper/backend/internal/clientip"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

// Feedback contains the optional site-wide operator settings.
type Feedback struct {
	Owners                  map[string]bool
	ReadDigest, WriteDigest string
}

// Config contains process settings including credentials. Do not log it.
type Config struct {
	Environment        string
	AuthMode           string
	PublicURL          string
	NanakoBaseURL      string
	NanakoClientID     string
	NanakoClientSecret string
	SessionSecret      string
	DatabaseURL        string
	ListenAddr         string
	StaticDir          string
	TrustedProxies     *clientip.Proxies
	App                *App
	Feedback           *Feedback
	Storage            Storage
	LogLevel           slog.Level

	AlbumMax, AlbumQuota int64
	UploadQuotas         capacity.Quotas
	StorageMinFree       int64
}

// Load accepts os.Getenv or an isolated test environment.
func Load(get func(string) string) (Config, error) {
	c := Config{
		Environment:        get("ENVIRONMENT"),
		AuthMode:           get("AUTH_MODE"),
		PublicURL:          get("PUBLIC_URL"),
		NanakoBaseURL:      get("NANAKO_BASE_URL"),
		NanakoClientID:     get("NANAKO_CLIENT_ID"),
		NanakoClientSecret: get("NANAKO_CLIENT_SECRET"),
		SessionSecret:      get("SESSION_SECRET"),
		DatabaseURL:        get("DATABASE_URL"),
		ListenAddr:         get("LISTEN_ADDR"),
		StaticDir:          get("STATIC_DIR"),
	}
	if c.ListenAddr == "" {
		c.ListenAddr = "127.0.0.1:8080"
	}
	if c.NanakoBaseURL == "" {
		c.NanakoBaseURL = "https://api.nanako.org"
	}
	if c.AuthMode == "dev" && c.PublicURL == "" {
		c.PublicURL = "http://" + c.ListenAddr
	}
	switch get("LOG_LEVEL") {
	case "", "info":
		c.LogLevel = slog.LevelInfo
	case "debug":
		c.LogLevel = slog.LevelDebug
	case "warn":
		c.LogLevel = slog.LevelWarn
	case "error":
		c.LogLevel = slog.LevelError
	default:
		return Config{}, errors.New("LOG_LEVEL must be debug, info, warn or error")
	}
	if err := c.validate(); err != nil {
		return Config{}, err
	}
	if err := c.feedback(get); err != nil {
		return Config{}, err
	}
	if err := c.app(get); err != nil {
		return Config{}, err
	}
	if err := c.album(get); err != nil {
		return Config{}, err
	}
	proxies, err := clientip.Parse(get("TRUSTED_PROXIES"))
	if err != nil {
		return Config{}, err
	}
	c.TrustedProxies = proxies
	if err := c.storage(get); err != nil {
		return Config{}, err
	}
	return c, nil
}

func (c Config) validate() error {
	switch c.Environment {
	case "development", "test", "production":
	default:
		return errors.New("ENVIRONMENT must be development, test or production")
	}
	if c.AuthMode != "dev" && c.AuthMode != "nanako" {
		return errors.New("AUTH_MODE must be dev or nanako")
	}
	if c.Environment == "production" && c.AuthMode == "dev" {
		return errors.New("AUTH_MODE=dev is forbidden in production")
	}
	if n := len(strings.TrimSpace(c.SessionSecret)); n < 32 || n > 1024 {
		return errors.New("SESSION_SECRET must contain 32 to 1024 bytes")
	}
	if err := ValidateDatabaseURL(c.DatabaseURL); err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(c.ListenAddr)
	n, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || portErr != nil || n == 0 {
		return errors.New("LISTEN_ADDR must specify host and port 1 to 65535")
	}
	if c.AuthMode == "dev" {
		ip, err := netip.ParseAddr(host)
		if err != nil || !ip.IsLoopback() {
			return errors.New("AUTH_MODE=dev requires a loopback IP in LISTEN_ADDR")
		}
	}
	if !origin(c.PublicURL, c.Environment == "production", c.AuthMode == "dev") {
		return errors.New("PUBLIC_URL must be a valid site origin")
	}
	if c.AuthMode == "nanako" {
		if !credential(c.NanakoClientID) {
			return errors.New("NANAKO_CLIENT_ID is required")
		}
		if !credential(c.NanakoClientSecret) {
			return errors.New("NANAKO_CLIENT_SECRET is required")
		}
		if !origin(c.NanakoBaseURL, c.Environment == "production", false) {
			return errors.New("NANAKO_BASE_URL must be a valid provider origin")
		}
	}
	return nil
}

func credential(s string) bool {
	return s != "" && len(s) <= 2048 && strings.TrimSpace(s) == s && !strings.ContainsAny(s, "\r\n\x00")
}

// Origins have no trailing slash. Appending /auth/callback must produce
// the exact URI registered by the operator, independent of the Host header.
func origin(raw string, production, local bool) bool {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 512 || u.Hostname() == "" || u.User != nil || raw != u.Scheme+"://"+u.Host || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if u.Port() != "" {
		n, parseErr := strconv.ParseUint(u.Port(), 10, 16)
		if parseErr != nil || n == 0 {
			return false
		}
	}
	ip, err := netip.ParseAddr(u.Hostname())
	loopback := u.Hostname() == "localhost" || err == nil && ip.IsLoopback()
	if local && !loopback {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http" && loopback && !production
}

// ValidateDatabaseURL is shared with the migration command, which does not
// need web credentials. Driver-specific settings are checked by the pool.
func ValidateDatabaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") ||
		u.Hostname() == "" || strings.Trim(u.Path, "/") == "" || u.Fragment != "" {
		return errors.New("DATABASE_URL must be a PostgreSQL URL with host and database")
	}
	return nil
}

func (c *Config) feedback(get func(string) string) error {
	f := &Feedback{Owners: map[string]bool{}, ReadDigest: get("FEEDBACK_READ_TOKEN_SHA256"), WriteDigest: get("FEEDBACK_WRITE_TOKEN_SHA256")}
	if f.ReadDigest != "" && !fields.Digest(f.ReadDigest) || f.WriteDigest != "" && !fields.Digest(f.WriteDigest) {
		return errors.New("feedback token digests must be lowercase SHA-256 hex")
	}
	if f.ReadDigest != "" && f.ReadDigest == f.WriteDigest {
		return errors.New("feedback read and write tokens must differ")
	}
	if value := get("FEEDBACK_OWNER_USER_IDS"); value != "" {

		for id := range strings.SplitSeq(value, ",") {
			if !core.ValidID(id) {
				return errors.New("FEEDBACK_OWNER_USER_IDS must contain UUIDv7 values")
			}
			f.Owners[id] = true
		}
	}
	if len(f.Owners) > 0 || f.ReadDigest != "" || f.WriteDigest != "" {
		c.Feedback = f
	}
	return nil
}
