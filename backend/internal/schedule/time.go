package schedule

import (
	"cmp"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

// Start returns a local HH:MM ordering hint. Never use a period's hint
// for connection calculations or persist it as an actual appointment.
func Start(item core.Record) string {
	t := core.Object(item.Data["time"])
	switch t.String("kind") {
	case "range", "exact":
		return t.String("start")
	case "period":
		switch strings.ToLower(strings.TrimSpace(t.String("label"))) {
		case "凌晨", "pre-dawn":
			return "03:00"
		case "清晨", "dawn":
			return "06:00"
		case "早上", "early", "早晨", "早饭", "早餐", "breakfast":
			return "08:00"
		case "上午", "morning":
			return "09:00"
		case "中午", "noon", "午饭", "午餐", "lunch":
			return "12:00"
		case "下午", "afternoon", "下午茶":
			return "15:00"
		case "傍晚", "dusk", "黄昏":
			return "18:00"
		case "晚上", "evening", "夜", "晚饭", "晚餐", "dinner":
			return "20:00"
		case "深夜", "night":
			return "23:00"
		}
	}
	return ""
}

// TimeOrder compares only the requested time, never the item's ID or
// position. A stable sort therefore preserves manual ties and custom labels.
func TimeOrder(a, b core.Record) int {
	classify := func(r core.Record) (int, string) {
		if start := Start(r); start != "" {
			return 0, start
		}
		if core.Object(r.Data["time"]).String("kind") == "period" {
			return 1, ""
		}
		return 2, ""
	}
	ac, at := classify(a)
	bc, bt := classify(b)
	return cmp.Or(cmp.Compare(ac, bc), cmp.Compare(at, bt))
}

// TimeFields validates the clock and returns the fields of its time kind.
// Writers reject extra keys before range errors. Anonymous readers copy only
// these fields, and never publish an invalid clock.
func TimeFields(d core.Data) ([]string, error) {
	switch d.String("kind") {
	case "none":
		return []string{"kind"}, nil
	case "period":
		if fields.Text(d["label"], 10) {
			return []string{"kind", "label"}, nil
		}
	case "exact":
		if fields.Clock(d.String("start")) {
			return []string{"kind", "start"}, nil
		}
	case "range":
		start, end := d.String("start"), d.String("end")
		if fields.Clock(start) && fields.Clock(end) {
			keys := []string{"kind", "start", "end"}
			if start >= end {
				return keys, core.Rule("invalid_time_range")
			}
			return keys, nil
		}
	}
	return nil, core.Invalid("time")
}
