package rules

import (
	"time"
	_ "time/tzdata" // Keep the site's IANA zone available in minimal images.
)

// BookingRule describes a site's regular reserved-seat sale and the advance
// window for the products identified by Advance.Scope.
type BookingRule struct {
	Key        string         `json:"key"`
	Name       string         `json:"name"`
	URL        string         `json:"url"`
	TimeZone   string         `json:"time_zone"`
	Sale       Opening        `json:"sale"`
	Advance    AdvanceBooking `json:"advance"`
	VerifiedAt string         `json:"verified_at"`
	Sources    []string       `json:"sources"`
}

// Opening counts back calendar months from the travel date in the site's zone.
type Opening struct {
	MonthsBefore int    `json:"months_before"`
	MissingDay   string `json:"missing_day"`
	Time         string `json:"time"`
}

// AdvanceBooking subtracts DaysBefore after resolving the month. ClosesAt
// and ResultsFrom are local times on the regular sale date.
type AdvanceBooking struct {
	Opening
	Kind        string `json:"kind"`
	Scope       string `json:"scope"`
	DaysBefore  int    `json:"days_before"`
	ClosesAt    string `json:"closes_at"`
	ResultsFrom string `json:"results_from"`
}

type schedule struct {
	zone          *time.Location
	advance, sale openingTime
}

type openingTime struct {
	months, days int
	hour, minute int
}

// Compile the embedded rules once for reminder lists with many tickets.
var schedules = japanSchedules()

func japanSchedules() map[string]schedule {
	result := make(map[string]schedule)
	for _, rule := range Japan().Booking {
		zone, err := time.LoadLocation(rule.TimeZone)
		if err != nil {
			panic("invalid booking time zone")
		}
		result[rule.Key] = schedule{
			zone:    zone,
			advance: rule.Advance.compile(rule.Advance.DaysBefore),
			sale:    rule.Sale.compile(0),
		}
	}
	return result
}

func (o Opening) compile(days int) openingTime {
	clock, err := time.Parse("15:04", o.Time)
	if err != nil || o.MissingDay != "first_of_next_month" {
		panic("invalid booking opening")
	}
	return openingTime{months: o.MonthsBefore, days: days, hour: clock.Hour(), minute: clock.Minute()}
}

func (o openingTime) at(ride time.Time) time.Time {
	// AddDate normalizes an absent day into the next month. JR uses its
	// first day even when normalization would land on the second or third.
	month := ride.AddDate(0, -o.months, 0)
	y, m, d := month.Date()
	if d != ride.Day() {
		d = 1
	}
	return time.Date(y, m, d-o.days, o.hour, o.minute, 0, 0, ride.Location())
}

// SaleOpenings returns the advance and regular opening instants in site-local
// time for a YYYY-MM-DD travel date. Result notifications are not openings.
// Unknown keys and invalid dates have no reminders.
func SaleOpenings(key, date string) []time.Time {
	s, ok := schedules[key]
	if !ok {
		return nil
	}
	ride, err := time.ParseInLocation(time.DateOnly, date, s.zone)
	if err != nil {
		return nil
	}
	return []time.Time{s.advance.at(ride), s.sale.at(ride)}
}
