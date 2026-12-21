package publicbook

import (
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

// Index the authorized rows once. Iterating the calendar also emits dates
// without an edited day, an item or a route.
func days(v *changes.View, first, last time.Time, photos *photoSet) []core.Data {
	items := map[string][]core.Record{}
	legs := map[string][]core.Record{}
	var stays []core.Record
	start, end := first.Format(time.DateOnly), last.Format(time.DateOnly)
	for _, r := range v.List("item") {
		d := r.Data
		date := d.String("date")
		if !core.ValidID(r.ID) || !itemType(d.String("type")) || !fields.Text(d["title"], 80) ||
			!fields.Date(date) || date < start || date > end || len(items[date]) >= schedule.MaxItems {
			continue
		}
		items[date] = append(items[date], r)
		if d.String("type") == "stay" && !core.Undecided(d) && stayDates(d, end) != nil {
			stays = append(stays, r)
		}
	}
	for _, r := range v.List("leg") {
		date := r.Data.String("date")
		legs[date] = append(legs[date], r)
	}
	out := []core.Data{}
	for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
		date := day.Format(time.DateOnly)
		row, _ := v.Get("day", date)
		night, found := schedule.Night(stays, date)
		var title any
		if found && photos.showStays {
			title = night.Data.String("title")
		}
		ordered := items[date]
		slices.SortFunc(ordered, schedule.Order)
		timeline := make([]core.Data, 0, len(ordered))
		for _, r := range ordered {
			timeline = append(timeline, item(r, end, photos))
		}
		out = append(out, core.Data{
			"date": date, "city": text(row.Data["city"], 40), "title": optionalTitle(row.Data["title"]),
			"stay_title": title, "stay_withheld": found && !photos.showStays,
			"photo": photos.get(core.Key{Kind: "day", ID: date}, row.Data["photo_id"]),
			"items": timeline, "legs": routes(ordered, legs[date]), "journals": []core.Data{},
		})
	}
	return out
}

func text(v any, limit int) any {
	if fields.String(v, limit) {
		return v
	}
	return nil
}

func optionalTitle(v any) any {
	if fields.Text(v, 80) {
		return v
	}
	return nil
}

var itemTypes = []string{"transport", "stay", "food", "sight", "shop", "other"}

func itemType(kind string) bool { return slices.Contains(itemTypes, kind) }

func item(r core.Record, end string, photos *photoSet) core.Data {
	d := r.Data
	kind := d.String("type")
	out := core.Data{
		"id": r.ID, "time": itemTime(core.Object(d["time"])), "type": kind, "highlight": d.Bool("highlight"),
		"title": nil, "note": nil, "place": nil, "links": []core.Data{},
		"transport": nil, "stay": nil, "withheld": false, "photo": nil,
	}
	if core.Undecided(d) {
		out["undecided"] = true
		out["withheld"] = kind == "stay" && !photos.showStays
		if !out.Bool("withheld") {
			out["title"] = d.String("title")
		}
		return out
	}
	switch kind {
	case "stay":
		out["stay"] = stayDates(d, end)
		if !photos.showStays {
			out["withheld"] = true
			return out
		}
	case "transport":
		out["transport"] = transport(core.Object(d["transport"]))
	}
	out["title"], out["note"] = d.String("title"), text(d["note"], 2000)
	out["place"], out["links"] = place(core.Object(d["place"])), links(d["links"])
	out["photo"] = photos.itemPhoto(r)
	return out
}

func itemTime(d core.Data) core.Data {
	start, end := d.String("start"), d.String("end")
	switch d.String("kind") {
	case "exact":
		if fields.Clock(start) {
			return core.Data{"kind": "exact", "start": start}
		}
	case "range":
		if fields.Clock(start) && fields.Clock(end) && start < end {
			return core.Data{"kind": "range", "start": start, "end": end}
		}
	case "period":
		if fields.Text(d["label"], 10) {
			return core.Data{"kind": "period", "label": d.String("label")}
		}
	}
	return core.Data{"kind": "none"}
}

func stayDates(d core.Data, end string) any {
	stay := core.Object(d["stay"])
	in, out := stay.String("check_in_date"), stay.String("check_out_date")
	if !fields.Date(in) || !fields.Date(out) || in != d.String("date") || in >= out || out > end {
		return nil
	}
	return core.Data{"check_in_date": in, "check_out_date": out}
}

func clock(value string) any {
	if fields.Clock(value) {
		return value
	}
	return nil
}

func transport(d core.Data) any {
	if !fields.Text(d["from"], 120) || !fields.Text(d["to"], 120) || !fields.Text(d["service"], 80) {
		return nil
	}
	return core.Data{
		"from": d.String("from"), "to": d.String("to"), "service": d.String("service"),
		"number": text(d["number"], 60), "depart_time": clock(d.String("depart_time")), "arrive_time": clock(d.String("arrive_time")),
	}
}

func place(d core.Data) any {
	if !fields.Text(d["name"], 120) {
		return nil
	}
	result := core.Data{"name": d.String("name"), "address": text(d["address"], 500), "maps_url": nil}
	link := d.String("maps_url")
	if d["maps_url"] == nil {
		link = "https://www.google.com/maps/search/?api=1&query=" + url.QueryEscape(d.String("name"))
	}
	if validURL(link) {
		result["maps_url"] = link
	}
	return result
}

// net/url accepts malformed IPv6 literals. The URI format in the public
// schema also rejects address zones and unbracketed IPv6 hosts.
func validURL(s string) bool {
	if !fields.URL(s) {
		return false
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	host := u.Hostname()
	if !strings.Contains(host, ":") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Zone() == "" && strings.HasPrefix(u.Host, "[")
}

func links(value any) []core.Data {
	out := []core.Data{}
	raw, _ := value.([]any)
	for _, entry := range raw {
		d := core.Object(entry)
		if fields.Text(d["label"], 80) && validURL(d.String("url")) {
			out = append(out, core.Data{"label": d.String("label"), "url": d.String("url")})
			if len(out) == 20 {
				break
			}
		}
	}
	return out
}

// A route URL can encode either endpoint, including a hidden night's address.
// A leg may refer only to items that appear in this day's projection.
func routes(items, rows []core.Record) []core.Data {
	slots := make([]core.Data, len(items)+1)
	positions := map[string]int{"": 0}
	for i, r := range items {
		positions[r.ID] = i + 1
	}
	for _, r := range rows {
		d := r.Data
		from, to := d.String("from_item_id"), d.String("to_item_id")
		if d["from_item_id"] != nil && !core.ValidID(from) || d["to_item_id"] != nil && !core.ValidID(to) ||
			!schedule.Adjacent(items, from, to) || slots[positions[from]] != nil {
			continue
		}
		mode := schedule.LegMode(d.String("mode"))
		if mode == "" {
			continue
		}
		leg := core.Data{
			"from_item_id": d["from_item_id"], "to_item_id": d["to_item_id"], "mode": mode,
			"minutes": nil, "note": text(d["note"], 500),
		}
		if fields.Text(d["line"], 100) {
			leg["line"] = d.String("line")
		}
		if minutes, ok := core.Int64(d["minutes"]); ok && minutes >= 0 && minutes <= 1440 {
			leg["minutes"] = minutes
		}
		slots[positions[from]] = leg
	}
	return slices.DeleteFunc(slots, func(d core.Data) bool { return d == nil })
}
