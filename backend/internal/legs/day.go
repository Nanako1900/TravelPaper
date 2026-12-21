package legs

import (
	"io/fs"
	"net/url"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

// Only an explicit override is stored. Editing an item or changing the night's
// stay immediately updates automatic directions, including conflict responses.
func project(v *changes.View, leg core.Record) core.Data {
	d := leg.Data
	normalizeStored(d)
	key, err := identify(d)
	if err != nil || validate(d) != nil {
		return nil
	}
	leg.Data = make(core.Data, len(legKeys))
	for _, k := range legKeys {
		leg.Data[k] = d[k]
	}
	if d["maps_url"] == nil {
		leg.Data["maps_url"] = key.directions(v, d.String("mode"))
	}
	return leg.Public()
}

func (r route) place(v *changes.View, id string) core.Data {
	var item core.Record
	if id == "" {
		night := r.date
		if r.from == "" {
			// Work in calendar dates so checkout mornings still start at
			// the previous night's hotel, even when another stay starts today.
			day, err := time.Parse(time.DateOnly, r.date)
			if err != nil {
				return nil
			}
			night = day.AddDate(0, 0, -1).Format(time.DateOnly)
		}
		item, _ = schedule.Night(v.List("item"), night)
	} else {
		item, _ = v.Get("item", id)
		if item.Data.String("date") != r.date {
			return nil
		}
	}
	return core.Object(item.Data["place"])
}

func (r route) directions(v *changes.View, mode string) any {
	from, to := r.place(v, r.from), r.place(v, r.to)
	origin, destination := strings.TrimSpace(from.String("name")), strings.TrimSpace(to.String("name"))
	if origin == "" || destination == "" {
		return nil
	}
	travel := "transit"
	switch mode {
	case "walk":
		travel = "walking"
	case "taxi", "car":
		travel = "driving"
	case "bike":
		travel = "bicycling"
	}
	makeURL := func(a, b string) string {
		return "https://www.google.com/maps/dir/?api=1&origin=" + url.QueryEscape(a) +
			"&destination=" + url.QueryEscape(b) + "&travelmode=" + travel
	}
	// Percent-encoded addresses can exceed HttpUrl's 2048-character limit.
	// Drop both addresses before giving up rather than truncating a location.
	withAddress := func(name string, place core.Data) string {
		return strings.TrimSpace(name + " " + strings.TrimSpace(place.String("address")))
	}
	if full := makeURL(withAddress(origin, from), withAddress(destination, to)); len(full) <= 2048 {
		return full
	}
	if short := makeURL(origin, destination); len(short) <= 2048 {
		return short
	}
	return nil
}

// Day takes the sorted schedule.Items for this local date. Slot zero precedes
// the first item and the last slot follows the final item. Missing legs leave
// empty slots, so a partial route still follows the item's sort order.
func Day(v *changes.View, date string, items []core.Record) (rows, checks []core.Data, err error) {
	rows, checks = []core.Data{}, []core.Data{}
	positions := map[string]int{"": 0}
	for i, item := range items {
		positions[item.ID] = i + 1
	}
	slots := make([]core.Data, len(items)+1)
	for _, leg := range v.List("leg") {
		if leg.Data.String("date") != date {
			continue
		}
		key, keyErr := identify(leg.Data)
		slot := positions[key.from]
		if keyErr != nil || !schedule.Adjacent(items, key.from, key.to) || slots[slot] != nil {
			return rows, checks, diagnostic.At("legs", "read stored endpoints", fs.ErrInvalid)
		}
		slots[slot] = v.Render(leg)
		if slots[slot] == nil {
			return rows, checks, diagnostic.At("legs", "read stored leg", fs.ErrInvalid)
		}
	}
	var total int64
	for i, leg := range slots {
		if leg == nil {
			continue
		}
		rows = append(rows, leg)
		if minutes, known := core.Int64(leg["minutes"]); known {
			total += minutes
			if check := connection(items, i, minutes); check != nil {
				checks = append(checks, check)
			}
		}
	}
	if total > 180 {
		checks = append(checks, core.Data{"kind": "long_transit", "item_id": nil, "minutes": total})
	}
	return rows, checks, nil
}

func connection(items []core.Record, slot int, minutes int64) core.Data {
	if slot == 0 {
		return nil
	}
	previous := items[slot-1]
	end, known := clock(previous, true)
	if !known {
		return nil
	}
	arrival := end + minutes
	if slot == len(items) {
		if arrival >= 23*60 {
			return core.Data{"kind": "late_return", "item_id": previous.ID, "minutes": nil}
		}
		return nil
	}
	next := items[slot]
	if start, ok := clock(next, false); ok && arrival > start {
		return core.Data{"kind": "tight_connection", "item_id": next.ID, "minutes": arrival - start}
	}
	return nil
}

// Local wall-clock minutes avoid the machine's time zone. An exact time is
// a point, while period and none cannot establish a connection deadline.
func clock(item core.Record, end bool) (int64, bool) {
	d := core.Object(item.Data["time"])
	field := "start"
	switch d.String("kind") {
	case "range":
		if end {
			field = "end"
		}
	case "exact":
	default:
		return 0, false
	}
	t, err := time.Parse("15:04", d.String(field))
	if err != nil {
		return 0, false
	}
	return int64(t.Hour()*60 + t.Minute()), true
}
