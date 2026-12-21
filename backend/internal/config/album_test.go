package config

import (
	"strings"
	"testing"
)

func TestAlbumLimits(t *testing.T) {
	var c Config
	values := map[string]string{}
	get := func(k string) string { return values[k] }
	if err := c.album(get); err != nil || c.AlbumMax != 100000000 || c.AlbumQuota != 20000000000 {
		t.Fatal("wrong default limits")
	}
	for _, key := range []string{"ALBUM_MAX_FILE_MB", "ALBUM_BOOK_QUOTA_GB"} {
		for _, bad := range []string{"-1", "0", "1.5", "1 MB", "99999999999999999999"} {
			values[key] = bad
			if err := c.album(get); err == nil || !strings.Contains(err.Error(), key) {
				t.Fatal("accepted invalid album limit", key)
			}
		}
		values[key] = "3"
	}
	if err := c.album(get); err != nil || c.AlbumMax != 3000000 || c.AlbumQuota != 3000000000 {
		t.Fatal("wrong configured limits")
	}
}
