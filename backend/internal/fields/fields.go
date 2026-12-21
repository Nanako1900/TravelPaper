// Package fields implements the small set of scalar constraints shared by
// commands. Nested objects are merged without changing the stored version.
package fields

import (
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"golang.org/x/text/currency"
)

// MaxAmount is the largest exact amount in the web contract.
const MaxAmount = 9007199254740991

// Exact requires every listed field, including explicitly nullable ones.
func Exact(d core.Data, keys ...string) bool {
	return len(d) == len(keys) && Only(d, keys...)
}

// Only restricts the keys of an object. Callers decide if it may be empty.
func Only(d core.Data, allowed ...string) bool {
	if d == nil {
		return false
	}
	for k := range d {
		if !slices.Contains(allowed, k) {
			return false
		}
	}
	return true
}

// Merge keeps explicit nulls for nullable properties. Arrays replace the
// whole field. Validate keys and required fields in the calling command.
func Merge(old, patch core.Data) core.Data {
	out := maps.Clone(old)
	if out == nil {
		out = core.Data{}
	}
	for k, value := range patch {
		if nested := core.Object(value); nested != nil {
			out[k] = Merge(core.Object(old[k]), nested)
		} else {
			out[k] = value
		}
	}
	return out
}

// Array supports both decoded JSON and typed slices from Go callers.
// Reject nil slices and oversize inputs before allocating a copy.
func Array[T any](raw any, limit int) []any {
	switch a := raw.(type) {
	case []any:
		if len(a) <= limit {
			return a
		}
	case []T:
		if a != nil && len(a) <= limit {
			out := make([]any, len(a))
			for i := range a {
				out[i] = a[i]
			}
			return out
		}
	}
	return nil
}

// Text validates nonblank UTF-8 text using schema character counts.
func Text(v any, limit int) bool {
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) != "" && String(v, limit)
}

// String accepts 1..limit characters without imposing the nonblank constraint.
func String(v any, limit int) bool {
	s, ok := v.(string)
	return ok && s != "" && utf8.ValidString(s) && !strings.ContainsRune(s, 0) && utf8.RuneCountInString(s) <= limit
}

// OptionalBool accepts an omitted flag but rejects an explicit null.
func OptionalBool(d core.Data, key string) bool {
	raw, present := d[key]
	_, ok := raw.(bool)
	return !present || ok
}

// Integer accepts JSON integers only.
func Integer(v any, low, high int64) bool {
	i, ok := core.Int64(v)
	return ok && i >= low && i <= high
}

var digestPattern = regexp.MustCompile("^[0-9a-f]{64}$")

// Digest requires a SHA-256 digest in canonical lowercase hexadecimal.
func Digest(s string) bool { return digestPattern.MatchString(s) }

// Categories returns the common itinerary and expense categories in report order.
func Categories() []string { return []string{"transport", "stay", "food", "sight", "shop", "other"} }

// Category checks one item type or spending category.
func Category(s string) bool { return slices.Contains(Categories(), s) }

// Currency validates the canonical ISO 4217 spelling.
func Currency(s string) bool {
	unit, err := currency.ParseISO(s)
	return err == nil && unit.String() == s
}

// Money validates a complete non-negative Money object, after a patch.
func Money(v any) bool {
	d := core.Object(v)
	return Only(d, "amount", "currency") && Integer(d["amount"], 0, MaxAmount) && Currency(d.String("currency"))
}

// Date accepts calendar days only, with both components zero padded.
func Date(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

// BookDates uses calendar labels at UTC midnight for date arithmetic, so
// a change of daylight saving time never adds or drops a day.
func BookDates(d core.Data) (first, last time.Time, err error) {
	first, startErr := time.Parse(time.DateOnly, d.String("start_date"))
	last, endErr := time.Parse(time.DateOnly, d.String("end_date"))
	switch {
	case startErr != nil:
		err = core.Invalid("start_date")
	case endErr != nil:
		err = core.Invalid("end_date")
	case last.Before(first) || last.After(first.AddDate(0, 0, 365)):
		err = core.Rule("invalid_date_range")
	}
	return first, last, err
}

// Clock checks the destination clock without interpreting a system time zone.
func Clock(s string) bool {
	if len(s) != 5 {
		return false
	}
	_, err := time.Parse("15:04", s)
	return err == nil
}

// URL validates a link for display. Fetching remote bytes requires a
// separate network policy; this predicate cannot authorize a fetch.
func URL(s string) bool {
	http := strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://")
	if !Text(s, 2048) || !http || strings.Contains(s, "\\") || strings.IndexFunc(s, unicode.IsSpace) >= 0 {
		return false
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || u.User != nil {
		return false
	}
	_, err = url.PathUnescape(u.RawQuery)
	return err == nil
}
