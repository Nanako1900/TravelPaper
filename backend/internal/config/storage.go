package config

import (
	"errors"
	"strings"
)

// Storage selects a single private backend for both HTTP and maintenance.
// S3 credentials are explicitly configured, never inherited from an SDK profile.
type Storage struct {
	Driver, Dir              string
	Endpoint, Region, Bucket string
	AccessKey, SecretKey     string
}

// LoadCleanup does not require identity provider or web session credentials.
func LoadCleanup(get func(string) string) (Config, error) {
	c := Config{DatabaseURL: get("DATABASE_URL"), StaticDir: get("STATIC_DIR")}
	if err := ValidateDatabaseURL(c.DatabaseURL); err != nil {
		return Config{}, err
	}
	if err := c.storage(get); err != nil {
		return Config{}, err
	}
	return c, nil
}

func (c *Config) storage(get func(string) string) error {
	s := Storage{
		Driver: get("ATTACHMENT_STORAGE"), Dir: get("ATTACHMENT_DIR"),
		Endpoint: get("S3_ENDPOINT"), Region: get("S3_REGION"), Bucket: get("S3_BUCKET"),
		AccessKey: get("S3_ACCESS_KEY"), SecretKey: get("S3_SECRET_KEY"),
	}
	switch s.Driver {
	case "", "local":
		s.Driver = "local"
		if s.Endpoint != "" || s.Region != "" || s.Bucket != "" || s.AccessKey != "" || s.SecretKey != "" {
			return errors.New("S3 settings require ATTACHMENT_STORAGE=s3")
		}
		if s.Dir == "" {
			s.Dir = ".local/attachments"
		}
		if strings.TrimSpace(s.Dir) == "" || strings.ContainsAny(s.Dir, "\r\n\x00") {
			return errors.New("invalid ATTACHMENT_DIR")
		}
	case "s3":
		if s.Dir != "" {
			return errors.New("ATTACHMENT_DIR requires local storage")
		}
		if !credential(s.Endpoint) || !credential(s.Region) || !credential(s.Bucket) || !credential(s.AccessKey) || !credential(s.SecretKey) {
			return errors.New("S3_ENDPOINT, S3_REGION, S3_BUCKET, S3_ACCESS_KEY and S3_SECRET_KEY are required")
		}
	default:
		return errors.New("ATTACHMENT_STORAGE must be local or s3")
	}
	c.Storage = s
	return nil
}
