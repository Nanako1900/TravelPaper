package itinerary

import (
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/days"
	"github.com/Nanako1900/TravelPaper/backend/internal/legs"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

// Day combines data from a single authorized book snapshot.
func Day(v *changes.View, date string) (core.Data, error) {
	summary, err := days.Summary(v, date)
	if err != nil {
		return nil, err
	}
	entries := schedule.Items(v, date)
	items := make([]core.Data, 0, len(entries))
	for _, r := range entries {
		row, readErr := render(v, r)
		if readErr != nil {
			return nil, readErr
		}
		items = append(items, row)
	}
	routes, checks, err := legs.Day(v, date, entries)
	if err != nil {
		return nil, err
	}
	return core.Data{"day": summary, "items": items, "legs": routes, "checks": checks}, nil
}
