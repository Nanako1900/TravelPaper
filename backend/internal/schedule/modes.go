package schedule

import "slices"

var modes = []string{"walk", "metro", "train", "high_speed_rail", "bus", "tram", "taxi", "car", "ferry", "flight", "bike", "other"}

// LegModes lists the values accepted on new writes.
func LegModes() []string { return slices.Clone(modes) }

// LegMode normalizes persisted routes, including older snapshots.
// Unknown values are not interchangeable with the explicit mode "other".
func LegMode(mode string) string {
	switch mode {
	case "subway":
		return "metro"
	case "jr":
		return "train"
	case "shinkansen":
		return "high_speed_rail"
	}
	if !slices.Contains(modes, mode) {
		return ""
	}
	return mode
}
