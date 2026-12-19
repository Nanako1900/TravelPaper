package book

import (
	"fmt"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

const maxPageSort = 128

func orderedPages(v *changes.View) []core.Record {
	pages := v.List("page")
	slices.SortFunc(pages, schedule.Order)
	return pages
}

func movePage(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	row, err := ed.Check("page", c.Target, c.Version)
	if err != nil {
		return changes.Result{}, err
	}
	if !fields.Only(c.Input, "after_page_id") {
		return changes.Result{}, core.Invalid("body")
	}
	after, present := c.Input["after_page_id"]
	if !present || after != nil && !core.ValidID(c.Input.String("after_page_id")) {
		return changes.Result{}, core.Invalid("after_page_id")
	}
	pages := orderedPages(ed.View)
	pages = slices.DeleteFunc(pages, func(p core.Record) bool { return p.ID == row.ID })
	at := 0
	if after != nil {
		i := slices.IndexFunc(pages, func(p core.Record) bool { return p.ID == after })
		if i < 0 {
			return changes.Result{}, core.Rule("invalid_move_target")
		}
		at = i + 1
	}
	key, err := pagePosition(ed, pages, at)
	if err != nil {
		return changes.Result{}, err
	}
	row.Data["sort"] = key
	next, err := ed.Move(row, c.Version, row.Data)
	if err != nil {
		return changes.Result{}, err
	}
	return changes.Result{Body: ed.Render(next)}, nil
}

// The moving page is already absent. Reserve one slot for its single
// versioned move, even if the other pages need new keys in the same group.
func pagePosition(ed *changes.Editor, pages []core.Record, at int) (string, error) {
	var lo, hi string
	if at > 0 {
		lo = pages[at-1].Data.String("sort")
	}
	if at < len(pages) {
		hi = pages[at].Data.String("sort")
	}
	if key := pageGap(lo, hi); key != "" {
		return key, nil
	}
	slot := func(i int) string { return fmt.Sprintf("%016x", i+1) }
	for i, p := range pages {
		if i >= at {
			i++
		}
		key := slot(i)
		if p.Data["sort"] == key {
			continue
		}
		p.Data["sort"] = key
		if _, err := ed.Move(p, &p.Version, p.Data); err != nil {
			return "", err
		}
	}
	return slot(at), nil
}

// Keep the lower prefix until there is a printable character strictly inside
// the gap. Once the prefix is below the upper key its suffix is unbounded.
// Supplied keys may contain any non-NUL Unicode, so count whole runes.
func pageGap(lo, hi string) string {
	left, right := []rune(lo), []rune(hi)
	var key []rune
	for i := range maxPageSort {
		a, b := '!', '~'+1
		if i < len(left) {
			a = left[i]
		}
		if len(right) > 0 {
			if i == len(right) || a > right[i] {
				return ""
			}
			b = right[i]
		}
		if first, last := max('!', a+1), min('~', b-1); first <= last {
			return string(append(key, (first+last)/2))
		}
		key = append(key, a)
		if a < b {
			right = nil
		}
	}
	return ""
}
