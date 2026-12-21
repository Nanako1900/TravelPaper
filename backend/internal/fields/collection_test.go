package fields

import (
	"slices"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestArrayDistinguishesEmptyMissingAndInvalidLists(t *testing.T) {
	for _, v := range []any{nil, []string(nil), []any(nil), []int{1}, []string{"a", "b"}, []any{"a", "b"}} {
		if Array[string](v, 1) != nil {
			t.Fatalf("unexpected list for %T", v)
		}
	}
	for _, v := range []any{[]string{}, []any{}} {
		if a := Array[string](v, 1); a == nil || len(a) != 0 {
			t.Fatalf("lost empty %T", v)
		}
	}
	for _, v := range []any{[]string{"a"}, []any{"a"}} {
		if !slices.Equal(Array[string](v, 1), []any{"a"}) {
			t.Fatalf("lost typed input %T", v)
		}
	}
}

func TestExplicitNullDoesNotActAsMissingFlag(t *testing.T) {
	for _, d := range []core.Data{nil, {}, {"enabled": true}, {"enabled": false}} {
		if !OptionalBool(d, "enabled") {
			t.Fatal("lost optional boolean")
		}
	}
	if OptionalBool(core.Data{"enabled": nil}, "enabled") || OptionalBool(core.Data{"enabled": "false"}, "enabled") {
		t.Fatal("accepted invalid flag")
	}
	if !Exact(core.Data{"name": nil}, "name") || Exact(core.Data{}, "name") || Exact(core.Data{"extra": nil}, "name") {
		t.Fatal("expected the exact set of nullable properties")
	}
}
