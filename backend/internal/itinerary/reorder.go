package itinerary

import (
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

func reorderDay(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	if c.Version != nil {
		return changes.Result{}, core.Invalid("If-Match")
	}
	if err := checkDate(ed.View, c.Target); err != nil {
		return changes.Result{}, err
	}
	if !fields.Only(c.Input, "items", "legs") {
		return changes.Result{}, core.Invalid("body")
	}
	rows := schedule.Items(ed.View, c.Target)
	legs := slices.DeleteFunc(ed.List("leg"), func(r core.Record) bool { return r.Data.String("date") != c.Target })
	if err := checkOrder(ed.View, c, rows, legs); err != nil {
		return changes.Result{}, err
	}
	if !slices.IsSortedFunc(rows, schedule.TimeOrder) {
		slices.SortStableFunc(rows, schedule.TimeOrder)
		if err := applyOrder(ed, rows, legs); err != nil {
			return changes.Result{}, err
		}
	}
	return changes.Result{Status: 200, Body: dayOrder(c.Target, rows)}, nil
}

func dayOrder(date string, rows []core.Record) core.Data {
	return core.Data{"date": date, "items": orderVersions(rows, "item_id")}
}

func orderVersions(rows []core.Record, key string) []core.Data {
	items := make([]core.Data, len(rows))
	for i, row := range rows {
		items[i] = core.Data{key: row.ID, "version": row.Version}
	}
	return items
}

func checkOrder(v *changes.View, c changes.Command, items, legs []core.Record) error {
	matches, err := matchOrder(items, c.Input["items"], "items", "item_id", schedule.MaxItems)
	if err != nil {
		return err
	}
	links, supplied := c.Input["legs"]
	if !supplied {
		links = []any{}
	}
	routesMatch, err := matchOrder(legs, links, "legs", "leg_id", schedule.MaxItems+1)
	if err != nil {
		return err
	}
	if !matches || !routesMatch {
		// Conflict envelopes always carry a versioned entity. As in
		// get_day, the day version is zero until its first edit.
		day, _ := v.Get("day", c.Target)
		current := dayOrder(c.Target, items)
		current["version"] = day.Version
		current["legs"] = orderVersions(legs, "leg_id")
		return &core.Error{Code: core.VersionConflict, Current: current}
	}
	return nil
}

// Match the exact set of versions. Item order matters, leg order does not.
func matchOrder(rows []core.Record, raw any, field, key string, limit int) (bool, error) {
	values := array[core.Data](raw, limit)
	if values == nil {
		return false, core.Invalid(field)
	}
	versions := make(map[string]int64, len(values))
	match := len(values) == len(rows)
	for i, value := range values {
		d := core.Object(value)
		version, ok := core.Int64(d["version"])
		if !fields.Only(d, key, "version") || !core.ValidID(d.String(key)) || !ok || version < 1 || version > 999999999999999 {
			return false, core.Invalid(field)
		}
		versions[d.String(key)] = version
		if key == "item_id" && match && rows[i].ID != d.String(key) {
			match = false
		}
	}
	for _, row := range rows {
		if versions[row.ID] != row.Version {
			return false, nil
		}
	}
	return match, nil
}

func applyOrder(ed *changes.Editor, rows, legs []core.Record) error {
	// Only the final order determines which legs survive. Log deletions
	// first so undo restores the old positions before restoring their legs.
	for _, leg := range legs {
		d := leg.Data
		if !schedule.Adjacent(rows, d.String("from_item_id"), d.String("to_item_id")) {
			if err := ed.Delete(leg, &leg.Version); err != nil {
				return diagnostic.At("itinerary", "remove displaced leg", err)
			}
		}
	}
	keys := reorderKeys(rows)
	if keys == nil {
		return respace(ed, rows)
	}
	for i, r := range rows {
		if keys[i] == r.Data.String("sort") {
			continue
		}
		updated, err := ed.Move(r, &r.Version, fields.Merge(r.Data, core.Data{"sort": keys[i]}))
		if err != nil {
			return diagnostic.At("itinerary", "reorder item", err)
		}
		rows[i] = updated
	}
	return nil
}

// The longest increasing subsequence of old keys is the largest set of
// rows we can leave untouched. A day has at most 300 items.
func reorderKeys(rows []core.Record) []string {
	length, prev := make([]int, len(rows)), make([]int, len(rows))
	end := -1
	for i, row := range rows {
		length[i], prev[i] = 1, -1
		for j, earlier := range rows[:i] {
			if length[j]+1 > length[i] && earlier.Data.String("sort") < row.Data.String("sort") {
				length[i], prev[i] = length[j]+1, j
			}
		}
		if end < 0 || length[i] > length[end] {
			end = i
		}
	}

	// Empty bounds represent the beginning and end of the day. Plan
	// every gap before moving anything, in case a gap needs fresh spacing.
	keys := make([]string, len(rows)+2)
	for i := end; i >= 0; i = prev[i] {
		keys[i+1] = rows[i].Data.String("sort")
	}
	left := 0
	for right := 1; right < len(keys); right++ {
		if right <= len(rows) && keys[right] == "" {
			continue
		}
		for j := left + 1; j < right; j++ {
			keys[j] = between(keys[j-1], keys[right])
			if keys[j] == "" {
				return nil
			}
		}
		left = right
	}
	return keys[1 : len(keys)-1]
}
