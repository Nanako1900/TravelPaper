package history

import (
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

type summary struct {
	total, ai         int
	categories, kinds map[string]int
}

func newSummary() summary {
	return summary{
		categories: map[string]int{"items": 0, "legs": 0, "bookings": 0, "ledger": 0, "attachments": 0, "pages": 0},
		kinds:      map[string]int{"add": 0, "modify": 0, "remove": 0},
	}
}

func (s *summary) count(d difference, ai bool) {
	s.total++
	if ai {
		s.ai++
	}
	s.categories[category[d.key.Kind]]++
	s.kinds[d.kind()]++
}

// Compare uses a required source and an optional destination snapshot.
// The AI filter applies to visible entries, never to either endpoint's budget.
func Compare(v *changes.View, from, to string, viaAIOnly bool) (core.Data, error) {
	start, err := v.Snapshot(from)
	if err != nil {
		return nil, err
	}
	end := changes.Snapshot{View: v}
	if to == "" {
		to = "now"
	}
	if to != "now" {
		target, lookupErr := v.Snapshot(to)
		if lookupErr != nil {
			return nil, lookupErr
		}
		end = target
	}
	before, after := document(start.View), document(end.View)
	diff := differences(v, before, after)
	ledger, err := compareLedger(before, after, v.Book().Data.String("settle_currency"))
	if err != nil {
		return nil, diagnostic.At("history", "compare budgets", err)
	}
	summary, sections, err := group(v, end, ledger, diff, viaAIOnly)
	if err != nil {
		return nil, err
	}
	return core.Data{
		"from": from, "to": to, "summary": summary, "sections": sections,
		"change_sets": referencedGroups(v, sections),
	}, nil
}

// Walk the final entries in display order so filtered or superseded edits
// cannot contribute a group, even when the reader can see it in activity.
func referencedGroups(v *changes.View, sections []core.Data) []core.Data {
	out := []core.Data{}
	seen := map[string]bool{}
	for _, section := range sections {
		entries, _ := section["entries"].([]core.Data)
		for _, entry := range entries {
			id := entry.String("change_set_id")
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			if row := v.ComparisonGroup(id); row != nil {
				out = append(out, row)
			}
		}
	}
	return out
}

func group(v *changes.View, end changes.Snapshot, ledger accounts, diff []difference, aiOnly bool) (core.Data, []core.Data, error) {
	totals := newSummary()
	sections := []core.Data{}
	var entries []core.Data
	var current string
	for _, d := range diff {
		src := d.source(v, end)
		ai := src.Actor.String("via") == string(core.MCP)
		if aiOnly && !ai {
			continue
		}
		entry, err := d.entry(v, src, ledger)
		if err != nil {
			return nil, nil, err
		}
		totals.count(d, ai)
		if key := d.section(); current != key || len(sections) == 0 {
			current, entries = key, nil
			sections = append(sections, core.Data{"key": key, "label": key})
		}
		entries = append(entries, entry)
		sections[len(sections)-1]["entries"] = entries
	}
	return core.Data{"total": totals.total, "via_ai": totals.ai, "by_category": totals.categories,
		"by_kind": totals.kinds, "budget": ledger.budget}, sections, nil
}

func (d difference) entry(v *changes.View, src changes.Source, ledger accounts) (core.Data, error) {
	entry := address(d.key)
	if d.key.Kind != "day" {
		delete(entry, "date")
	}
	title := d.content().Data["title"]
	if d.key.Kind == "expense" {
		title = d.content().Data["description"]
	}
	current, _ := v.Get(d.key.Kind, d.key.ID)
	entry["version"], entry["title"], entry["kind"] = current.Version, title, d.kind()
	entry["count"], entry["fields"] = 1, d.fields()
	entry["actor"], entry["change_set_id"] = nil, nullable(src.GroupID)
	if src.Actor != nil {
		entry["actor"] = src.Actor
	}
	switch category[d.key.Kind] {
	case "pages":
		left, right := d.before.Data.String("body_md"), d.after.Data.String("body_md")
		if left != right {
			entry["paragraphs"] = paragraphs(left, right)
		}
	case "ledger":
		effects, err := ledger.effects(d)
		if err != nil {
			return nil, diagnostic.At("history", "compare balance effects", err)
		}
		entry["balance_effects"] = effects
	}
	return entry, nil
}
