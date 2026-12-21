// Package completeness checks the applied itinerary in an authorized book view.
package completeness

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

// Check reports dates, stable issue codes and the affected IDs. An empty
// date selects the book's entire local calendar.
func Check(v *changes.View, date string) (core.Data, error) {
	dates, err := calendar(v.Book().Data, date)
	if err != nil {
		return nil, err
	}
	p := collect(v, dates)
	days := make([]core.Data, 0, len(dates))
	count := 0
	checkout := p.priorCheckout
	for _, date := range dates {
		d := p.days[date]
		// A checkout today still supplies this morning's origin. Today's
		// arrivals only count for tonight and subsequent mornings.
		fromStay := date <= checkout
		checkout = max(checkout, d.checkout)
		slices.SortFunc(d.items, schedule.Order)
		issues := []core.Data{}
		report := reporter(&issues, core.Data{})
		report("missing_day_city", strings.TrimSpace(d.meta.String("city")) == "")
		report("missing_day_title", strings.TrimSpace(d.meta.String("title")) == "")
		report("empty_day", len(d.items) == 0)
		report("missing_day_photo", !p.photos[core.Key{Kind: "day", ID: date}])
		for _, item := range d.items {
			p.itemIssues(&issues, item, d.meta.String("city"))
		}
		issues = d.missingLegs(issues, date, fromStay, date < checkout)
		issues = conflicts(issues, d.items)
		count += len(issues)
		days = append(days, core.Data{"date": date, "issues": issues})
	}
	return core.Data{"days": days, "issue_count": count}, nil
}

func calendar(book core.Data, date string) ([]string, error) {
	if date != "" && (len(date) != len(time.DateOnly) || !fields.Date(date)) {
		return nil, core.Invalid("date")
	}
	dates, err := schedule.Dates(book)
	if err != nil {
		return nil, diagnostic.At("completeness", "read calendar span", err)
	}
	if date == "" {
		return dates, nil
	}
	if date < dates[0] || date > dates[len(dates)-1] {
		return nil, &core.Error{Code: core.NotFound}
	}
	return []string{date}, nil
}

type plan struct {
	days          map[string]*day
	photos        map[core.Key]bool
	booked        map[string]bool
	priorCheckout string
}

type day struct {
	meta     core.Data
	items    []core.Record
	legs     map[leg]bool
	checkout string
}

type leg struct{ from, to string }

// Read each relevant row once. Reverse links come from their live targets,
// never from a stored cover choice or a projected booking_id.
func collect(v *changes.View, dates []string) plan {
	p := plan{days: make(map[string]*day), photos: make(map[core.Key]bool), booked: make(map[string]bool)}
	for _, date := range dates {
		p.days[date] = &day{legs: make(map[leg]bool)}
	}
	for _, key := range v.LiveKeys() {
		switch key.Kind {
		case "day", "item", "attachment", "booking", "leg":
		default:
			continue
		}
		r, ok := v.Get(key.Kind, key.ID)
		if !ok || r.PrivateTo != "" {
			continue
		}
		data := r.Data
		switch key.Kind {
		case "day":
			if d := p.days[key.ID]; d != nil {
				d.meta = data
			}
		case "item":
			p.addItem(r, dates[0])
		case "attachment":
			if data.String("role") == "photo" && data.String("visibility") == "book" {
				target := core.Object(data["target"])
				p.photos[core.Key{Kind: target.String("type"), ID: target.String("id")}] = true
			}
		case "booking":
			p.booked[data.String("item_id")] = true
		case "leg":
			if d := p.days[data.String("date")]; d != nil {
				d.addLeg(data)
			}
		}
	}
	return p
}

// Only an explicit null denotes the overnight stay. A malformed or absent
// endpoint must not appear to satisfy a missing first or last leg.
func (d *day) addLeg(data core.Data) {
	for _, key := range []string{"from_item_id", "to_item_id"} {
		if id, ok := data[key]; !ok || id != nil && data.String(key) == "" {
			return
		}
	}
	d.legs[leg{data.String("from_item_id"), data.String("to_item_id")}] = true
}

func (p *plan) addItem(item core.Record, first string) {
	if d := p.days[item.Data.String("date")]; d != nil {
		d.items = append(d.items, item)
	}
	stay := core.Object(item.Data["stay"])
	if item.Data.String("type") == "stay" && stay != nil {
		// Seed a filtered calendar with earlier arrivals. Keeping the latest
		// checkout preserves long stays even when shorter ones overlap.
		in, out := stay.String("check_in_date"), stay.String("check_out_date")
		if in < first {
			p.priorCheckout = max(p.priorCheckout, out)
		} else if arrival := p.days[in]; arrival != nil {
			arrival.checkout = max(arrival.checkout, out)
		}
	}
}

// Preserve the order of the checks. Each issue owns its own identifiers.
func reporter(issues *[]core.Data, ids core.Data) func(string, bool) {
	return func(code string, failed bool) {
		if failed {
			row := maps.Clone(ids)
			row["code"] = code
			*issues = append(*issues, row)
		}
	}
}

func (p plan) itemIssues(issues *[]core.Data, item core.Record, city string) {
	d := item.Data
	report := reporter(issues, core.Data{"item_id": item.ID})
	kind := strings.TrimSpace(core.Object(d["time"]).String("kind"))
	report("missing_time", kind == "" || kind == "none")
	title := strings.TrimSpace(d.String("title"))
	undecided := core.Undecided(d)
	if !undecided {
		// Choosing a candidate copies its fields. Photos stay at their source.
		target := item.Key
		if id := d.String("chosen_candidate_id"); id != "" {
			target = core.Key{Kind: "candidate", ID: id}
		}
		rule := core.Object(d["transport"]).String("booking_rule")
		requested := d.Bool("booking_requested") || d.Bool("needs_booking") || strings.TrimSpace(rule) != ""
		report("missing_address", missingAddress(d))
		report("missing_item_photo", (d.Bool("highlight") || d.String("type") == "stay") && !p.photos[target])
		report("missing_booking", requested && !p.booked[item.ID])
		report("title_has_city", cityLabel(title, strings.TrimSpace(city)))
	}
	report("title_has_status", statusLabel(title))
	if !undecided {
		return
	}
	*issues = append(*issues, core.Data{"code": "undecided_item", "item_id": item.ID, "decide_by": d["decide_by"]})
	choices, _ := d["candidates"].([]any)
	report("too_few_candidates", len(choices) < 2)
	for _, raw := range choices {
		c := core.Object(raw)
		id := c.String("id")
		check := reporter(issues, core.Data{"item_id": item.ID, "candidate_id": id})
		links, _ := c["links"].([]any)
		check("missing_candidate_estimate", core.Object(c["estimate"]) == nil)
		check("missing_candidate_link", !slices.ContainsFunc(links, func(link any) bool { return fields.URL(core.Object(link).String("url")) }))
		check("missing_candidate_address", missingAddress(c))
		check("missing_candidate_photo", !p.photos[core.Key{Kind: "candidate", ID: id}])
	}
}

func missingAddress(d core.Data) bool {
	return strings.TrimSpace(core.Object(d["place"]).String("address")) == ""
}

func (d *day) missingLegs(issues []core.Data, date string, fromStay, toStay bool) []core.Data {
	if len(d.items) == 0 {
		return issues
	}
	check := func(from, to string) {
		if !d.legs[leg{from, to}] {
			issues = append(issues, core.Data{"code": "missing_leg", "from_item_id": endpoint(from), "to_item_id": endpoint(to)})
		}
	}
	// A stay is on its check-in day's timeline, so yesterday's stay
	// can never be today's first item. A hotel change still needs a leg.
	first, last := d.items[0], d.items[len(d.items)-1]
	if fromStay && first.Data.String("type") != "transport" {
		check("", first.ID)
	}
	for i := 1; i < len(d.items); i++ {
		check(d.items[i-1].ID, d.items[i].ID)
	}
	if toStay && last.Data.String("type") != "transport" {
		// Only a same-day check-in can be a trip back to itself.
		if stay, _ := schedule.Night(d.items, date); stay.ID != last.ID {
			check(last.ID, "")
		}
	}
	return issues
}

func endpoint(id string) any {
	if id == "" {
		return nil
	}
	return id
}

func conflicts(issues []core.Data, items []core.Record) []core.Data {
	var latest, previous string
	for _, item := range items {
		start := schedule.Start(item)
		if start == "" {
			continue
		}
		if start < latest {
			issues = append(issues, core.Data{"code": "time_order_conflict", "previous_item_id": previous, "item_id": item.ID})
		} else if start > latest {
			latest, previous = start, item.ID
		}
	}
	return issues
}
