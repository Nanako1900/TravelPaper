package sharing

import (
	"io/fs"
	"regexp"
	"sort"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

var timestamp = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`)

func location(zone string) (*time.Location, error) {
	if zone == "" || zone == "Local" {
		return nil, diagnostic.At("sharing", "load book timezone", fs.ErrInvalid)
	}
	loc, err := time.LoadLocation(zone)
	return loc, diagnostic.At("sharing", "load book timezone", err)
}

// An inclusive date ends as soon as the local calendar advances. A day may
// not last 24 hours and some zones even skip midnight. Find the boundary
// in absolute seconds and persist it once, independent of later zone edits.
func endOfDay(day, zone string) (time.Time, error) {
	base, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return time.Time{}, core.Invalid("expires_on")
	}
	loc, err := location(zone)
	if err != nil {
		return time.Time{}, err
	}
	// Every possible midnight lies within one day of the UTC boundary.
	seconds := sort.Search(48*60*60, func(i int) bool {
		y, m, d := base.Add(time.Duration(i) * time.Second).In(loc).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).After(base)
	})
	end := base.Add(time.Duration(seconds) * time.Second)
	if end.Year() > 9999 || end.Add(-time.Second).In(loc).Format(time.DateOnly) != day {
		return time.Time{}, core.Invalid("expires_on")
	}
	return end, nil
}

func deadline(data, input core.Data, zone string) error {
	at, instant := input["expires_at"]
	on, calendar := input["expires_on"]
	switch {
	case instant && calendar:
		return core.Invalid("expires_at", "expires_on")
	case instant && at != nil:
		raw := input.String("expires_at")
		if !timestamp.MatchString(raw) {
			return core.Invalid("expires_at")
		}
		parsed, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return core.Invalid("expires_at")
		}
		data["expires_at"] = parsed.Format(time.RFC3339Nano)
		day, err := lastDay(data, zone)
		if err != nil {
			return err
		}
		if day == nil {
			return core.Invalid("expires_at")
		}
	case calendar && on != nil:
		end, err := endOfDay(input.String("expires_on"), zone)
		if err != nil {
			return err
		}
		data["expires_at"] = end.Format(time.RFC3339)
	case instant || calendar:
		data["expires_at"] = nil
	}
	return nil
}

func lastDay(data core.Data, zone string) (any, error) {
	if data["expires_at"] == nil {
		return nil, nil
	}
	end, err := time.Parse(time.RFC3339Nano, data.String("expires_at"))
	if err != nil {
		return nil, diagnostic.At("sharing", "decode expiry", fs.ErrInvalid)
	}
	loc, err := location(zone)
	if err != nil {
		return nil, err
	}
	last := end.Add(-time.Nanosecond).In(loc)
	if last.Year() < 0 || last.Year() > 9999 {
		// A later timezone edit can move the local date outside RFC 3339.
		// Keep the exact UTC expiry and allow the link to be revoked.
		return nil, nil
	}
	return last.Format(time.DateOnly), nil
}
