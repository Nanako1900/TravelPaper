package core

import (
	"slices"
	"testing"
)

func TestWindowUsesVisibleKeysAndStopsAtTheLastPage(t *testing.T) {
	rows := []string{"one", "three", "four", "six"}
	key := func(s string) string { return s }
	first, cursor, ok := Window(rows, "", 2, key)
	if !ok || !slices.Equal(first, rows[:2]) || cursor != "three" {
		t.Fatal("wrong first page")
	}
	last, cursor, ok := Window(rows, "three", 2, key)
	if !ok || !slices.Equal(last, rows[2:]) || cursor != nil {
		t.Fatal("a full final page has no next cursor")
	}
	empty, cursor, ok := Window(rows, "six", 2, key)
	if !ok || empty == nil || len(empty) != 0 || cursor != nil {
		t.Fatal("a cursor at the end returns an empty array")
	}
	if _, _, ok = Window(rows, "two", 2, key); ok {
		t.Fatal("a hidden or missing cursor must not restart the list")
	}
	if _, _, ok = Window(rows, "", 0, key); ok {
		t.Fatal("a zero limit must not issue an unusable cursor")
	}
}
