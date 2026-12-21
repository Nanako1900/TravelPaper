package schedule

import (
	"slices"
	"testing"
)

func TestLegModesSeparateNewInputFromLegacyReads(t *testing.T) {
	values := []string{"walk", "metro", "train", "high_speed_rail", "bus", "tram", "taxi", "car", "ferry", "flight", "bike", "other"}
	if !slices.Equal(LegModes(), values) {
		t.Fatal(LegModes())
	}
	for _, name := range values {
		if LegMode(name) != name {
			t.Fatal(name)
		}
	}
	for old, newMode := range map[string]string{"subway": "metro", "jr": "train", "shinkansen": "high_speed_rail", "unknown": "", "Metro": "", "": ""} {
		if got := LegMode(old); got != newMode {
			t.Errorf("stored %q gave %q, want %q", old, got, newMode)
		}
	}
}
