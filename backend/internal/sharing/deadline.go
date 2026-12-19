package sharing

import (
	"io/fs"
	"regexp"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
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
func endOfDay(day string, loc *time.Location) (time.Time, error) {
	base, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return time.Time{}, core.Invalid("expires_on")
	}
	next := base.AddDate(0, 0, 1).Unix()
	lo, hi := next-24*60*60, next+24*60*60
	for lo+1 < hi {
		mid := lo + (hi-lo)/2
		y, m, d := time.Unix(mid, 0).In(loc).Date()
		if !time.Date(y, m, d, 0, 0, 0, 0, time.UTC).After(base) {
			lo = mid
		} else {
			hi = mid
		}
	}
	end := time.Unix(hi, 0).UTC()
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
		day := input.String("expires_on")
		if !fields.Date(day) {
			return core.Invalid("expires_on")
		}
		loc, err := location(zone)
		if err != nil {
			return err
		}
		end, err := endOfDay(day, loc)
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
