package config

import (
	"errors"
	"strconv"

	"github.com/Nanako1900/TravelPaper/backend/internal/capacity"
)

// Decimal units match the advertised request and book limits.
func (c *Config) album(get func(string) string) error {
	for _, v := range []struct {
		name                    string
		unit, fallback, maximum int64
		dst                     *int64
	}{
		{"ALBUM_MAX_FILE_MB", 1_000_000, 100, 5000, &c.AlbumMax},
		{"ALBUM_BOOK_QUOTA_GB", 1_000_000_000, 20, 9_007_199, &c.AlbumQuota},
		{"STORAGE_ACCOUNT_QUOTA_GB", 1_000_000_000, capacity.DefaultAccountGB, 9_007_199, &c.UploadQuotas.Account},
		{"STORAGE_SITE_QUOTA_GB", 1_000_000_000, capacity.DefaultSiteGB, 9_007_199, &c.UploadQuotas.Site},
		{"STORAGE_MIN_FREE_MB", 1_000_000, capacity.DefaultFreeMB, 9_007_199_254, &c.StorageMinFree},
	} {
		n := v.fallback
		if raw := get(v.name); raw != "" {
			value, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || value < 1 || value > v.maximum || strconv.FormatInt(value, 10) != raw {
				return errors.New(v.name + " is outside the supported range")
			}
			n = value
		}
		*v.dst = n * v.unit
	}
	return nil
}
