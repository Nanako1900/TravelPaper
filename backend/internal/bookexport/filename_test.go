package bookexport

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestArchiveNameCountsBytesAfterSanitizing(t *testing.T) {
	// The replacement rune for invalid input can take more bytes than the original.
	raw := strings.Repeat("\xff", 85) + ".jpeg"
	want := strings.Repeat("\ufffd", 71) + ".jpeg"
	if got := safeName(raw); got != want || !utf8.ValidString(got) {
		t.Errorf("unexpected archive name %q", got)
	}
	if got := safeName(strings.Repeat("旅", 88) + ".png"); got != strings.Repeat("旅", 71)+".png" {
		t.Errorf("truncated extension or rune in %q", got)
	}
}
