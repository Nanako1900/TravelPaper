package schedule

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func timed(value core.Data) core.Record {
	return core.Record{Data: core.Data{"time": value}}
}

func TestPeriodOrderingUsesLocalHintsOnly(t *testing.T) {
	for _, pair := range []struct{ label, english, hint string }{
		{"凌晨", "pre-dawn", "03:00"}, {"清晨", "dawn", "06:00"}, {"早上", "early", "08:00"},
		{"上午", "morning", "09:00"}, {"中午", "noon", "12:00"}, {"下午", "afternoon", "15:00"},
		{"傍晚", "dusk", "18:00"}, {"晚上", "evening", "20:00"}, {"深夜", "night", "23:00"},
	} {
		for _, label := range []string{pair.label, " " + pair.english + " "} {
			item := timed(core.Data{"kind": "period", "label": label})
			if got := Start(item); got != pair.hint || core.Object(item.Data["time"])["start"] != nil {
				t.Errorf("%q gave %q, want %q without modifying the document", label, got, pair.hint)
			}
			for _, kind := range []string{"exact", "range"} {
				clock := core.Data{"kind": kind, "start": pair.hint}
				if kind == "range" {
					clock["end"] = "23:30"
				}
				if TimeOrder(item, timed(clock)) != 0 {
					t.Errorf("%q did not tie %s %s", label, kind, pair.hint)
				}
			}
		}
	}
}

func TestTimeOrderDistinguishesUnrecognizedPeriodsFromNoTime(t *testing.T) {
	rows := []core.Record{
		timed(core.Data{"kind": "exact", "start": "00:00"}),
		timed(core.Data{"kind": "period", "label": " NoON "}),
		timed(core.Data{"kind": "exact", "start": "23:59"}),
		timed(core.Data{"kind": "period", "label": "雾川"}),
		timed(core.Data{"kind": "none"}),
	}
	if Start(rows[1]) != "12:00" || Start(rows[3]) != "" || Start(rows[4]) != "" {
		t.Fatal("wrong clock hint")
	}
	for i, a := range rows {
		for j, b := range rows {
			if c := TimeOrder(a, b); (c < 0) != (i < j) || (c > 0) != (i > j) {
				t.Fatalf("TimeOrder(%d, %d) = %d", i, j, c)
			}
		}
	}
}

func TestPeriodAliasesAreExactAndUseTheSameLocalClock(t *testing.T) {
	for _, group := range []struct {
		when   string
		labels []string
	}{
		{"08:00", []string{"早晨", "早饭", "早餐", "breakfast"}},
		{"12:00", []string{"午饭", "午餐", "lunch"}},
		{"15:00", []string{"下午茶"}},
		{"18:00", []string{"黄昏"}},
		{"20:00", []string{"夜", "晚饭", "晚餐", "dinner"}},
	} {
		for _, label := range group.labels {
			r := timed(core.Data{"kind": "period", "label": " " + label + " "})
			if got := Start(r); got != group.when {
				t.Errorf("%q gave %q, want %q", label, got, group.when)
			}
		}
	}
	for _, label := range []string{"午饭后", "晚餐前", "nightfall"} {
		if got := Start(timed(core.Data{"kind": "period", "label": label})); got != "" {
			t.Errorf("%q unexpectedly matched %q", label, got)
		}
	}
}
