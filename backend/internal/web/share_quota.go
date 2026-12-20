package web

import (
	"net/netip"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/clientip"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"golang.org/x/time/rate"
)

// One quota per route, with independent source maps so that even a full
// invalid-token map cannot displace a valid reader.
type shareQuota struct {
	valid, invalid *clientip.Quota
}

func newShareQuota(limit rate.Limit, burst int) shareQuota {
	return shareQuota{valid: clientip.NewQuota(limit, burst), invalid: clientip.NewQuota(limit, burst)}
}

func (q shareQuota) charge(source netip.Addr, valid bool, now time.Time) error {
	bucket := q.invalid
	if valid {
		bucket = q.valid
	}
	if !bucket.Allow(source, now) {
		return &core.Error{Code: core.RateLimited}
	}
	return nil
}
