package history

import (
	"cmp"
	"maps"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

type highlight struct {
	changes.Source
	count int
}

func highlights(groups map[string]*highlight) []core.Data {
	rows := slices.Collect(maps.Values(groups))
	slices.SortFunc(rows, func(a, b *highlight) int {
		return cmp.Or(b.At.Compare(a.At), cmp.Compare(b.GroupID, a.GroupID))
	})
	out := []core.Data{}
	for _, g := range rows[:min(3, len(rows))] {
		var text any
		if g.Summary != nil {
			text = *g.Summary
		}
		out = append(out, core.Data{"change_set_id": g.GroupID, "actor": g.Actor, "summary": text, "op_count": g.count})
	}
	return out
}

// Baseline counts the same visible differences as Compare. A summary cannot
// disclose a private group's activity, including through operation counts.
func Baseline(v *changes.View) core.Data {
	final, ok := v.Final()
	if !ok {
		return nil
	}
	diff := differences(v, document(final.View), document(v))
	ai := 0
	groups := map[string]*highlight{}
	for _, d := range diff {
		src, _ := v.Origin(d.key, v.Revision(d.key))
		if src.GroupID == "" {
			continue
		}
		if src.Actor.String("via") == string(core.MCP) {
			ai++
		}
		g := groups[src.GroupID]
		if g == nil {
			g = &highlight{Source: src}
			groups[src.GroupID] = g
		}
		if src.At.After(g.At) {
			g.At = src.At
		}
		g.count++
	}
	return core.Data{
		"snapshot_id": final.ID, "set_at": final.CreatedAt.UTC(), "set_by_member_id": nullable(final.MemberID),
		"changes_since": len(diff), "ai_changes_since": ai, "highlights": highlights(groups),
	}
}

// Drifts computes every date in one pass for a calendar read. A move across
// dates affects both timelines, even though Compare lists that move once.
func Drifts(v *changes.View) map[string]int {
	out := map[string]int{}
	final, ok := v.Final()
	if !ok {
		return out
	}
	before, now := document(final.View), document(v)
	for _, d := range differences(v, before, now) {
		switch d.key.Kind {
		case "day":
			out[d.key.ID]++
		case "item", "leg":
			date := d.section()
			out[date]++
			if old := d.before.Data.String("date"); old != "" && old != date {
				out[old]++
			}
		case "attachment":
			if fields.Date(d.fileSection) {
				out[d.fileSection]++
			}
			if old := fileSection(d.before, before); old != d.fileSection && fields.Date(old) {
				out[old]++
			}
		}
	}
	return out
}

// Drift is the number of visible itinerary changes on one local date.
func Drift(v *changes.View, date string) int { return Drifts(v)[date] }
