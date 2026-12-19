package book

import (
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func TestPageGapStaysStrictAcrossUnicodeAndRepeatedInsertions(t *testing.T) {
	for _, bounds := range [][2]string{{"", ""}, {"", "A"}, {"A", "B"}, {"雾川", "雾川Z"}, {"星原", ""}} {
		for _, prepend := range []bool{true, false} {
			lo, hi := bounds[0], bounds[1]
			for range 300 {
				key := pageGap(lo, hi)
				if !fields.Text(key, 128) || key <= lo || hi != "" && key >= hi {
					t.Fatalf("invalid or exhausted key %q between %q and %q", key, lo, hi)
				}
				if prepend {
					hi = key
				} else {
					lo = key
				}
			}
		}
	}
	prefix := strings.Repeat("雾", 127)
	lo, hi := prefix+"a", prefix+"z"
	if key := pageGap(lo, hi); !fields.Text(key, 128) || key <= lo || key >= hi {
		t.Fatal("a 128-character Unicode key should fit this gap")
	}
}
