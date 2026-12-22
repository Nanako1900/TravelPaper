package itinerary

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

const maxKeyLength = 256

func move(ed *changes.Editor, item core.Record, input core.Data) (changes.Result, error) {
	if !fields.Only(input, "date", "after_item_id") {
		return changes.Result{}, core.Invalid("body")
	}
	date, after := input.String("date"), input.String("after_item_id")
	if err := checkDate(ed.View, date); err != nil {
		return changes.Result{}, err
	}
	if input["after_item_id"] != nil && !core.ValidID(after) {
		return changes.Result{}, core.Invalid("after_item_id")
	}
	if err := moveStays(ed.View, item.Data, date); err != nil {
		return changes.Result{}, err
	}
	item.Data["date"] = date
	if err := position(ed, &item, &after); err != nil {
		return changes.Result{}, err
	}
	next, err := ed.Move(item, &item.Version, item.Data)
	if err == nil {
		ed.NoteInsertAfter(after)
	}
	return saved(ed, next, nil, 200, diagnostic.At("itinerary", "move item", err))
}

// A choice can be reversed. Shift the live stay, every alternative and
// the original slot by the same number of nights.
func moveStays(v *changes.View, item core.Data, date string) error {
	options := []any{item}
	if rows := candidateList(item); len(rows) > 0 {
		options = slices.Concat(options, rows, []any{item["_slot"]})
	}
	// The destination was checked before moving. UTC calendar arithmetic
	// preserves night counts across daylight saving changes.
	start, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return diagnostic.At("itinerary", "read stay dates", fs.ErrInvalid)
	}
	for _, raw := range options {
		stay := core.Object(core.Object(raw)["stay"])
		if stay == nil {
			continue
		}
		in, inErr := time.Parse(time.DateOnly, stay.String("check_in_date"))
		out, outErr := time.Parse(time.DateOnly, stay.String("check_out_date"))
		if inErr != nil || outErr != nil || !in.Before(out) || out.After(in.AddDate(0, 0, 365)) {
			return diagnostic.At("itinerary", "read stay dates", fs.ErrInvalid)
		}
		end := start.Add(out.Sub(in)).Format(time.DateOnly)
		if !schedule.InBook(v, end) {
			return core.Rule("date_outside_book")
		}
		stay["check_in_date"], stay["check_out_date"] = date, end
	}
	return nil
}

func position(ed *changes.Editor, next *core.Record, after *string) error {
	rows := schedule.Items(ed.View, next.Data.String("date"))
	peers := func() []core.Record {
		return slices.DeleteFunc(slices.Clone(rows), func(r core.Record) bool { return r.ID == next.ID })
	}
	others := peers()
	if len(others) >= schedule.MaxItems {
		return core.Rule("day_item_limit")
	}
	at := insertionIndex(others, *next, after)
	if at < 0 {
		return core.Rule("invalid_move_target")
	}
	key := gap(others, at)
	if key == "" {
		// A restored key can tie a live one. Long sequences of edits can
		// also exhaust a gap. Space the rows in their current order, logging
		// each move in the same transaction so the old keys are reversible.
		if err := respace(ed, rows); err != nil {
			return err
		}
		for _, r := range rows {
			if r.ID == next.ID {
				next.Version = r.Version
			}
		}
		key = gap(peers(), at)
	}
	next.Data["sort"] = key
	return deleteLegs(ed, schedule.Displaced(ed.View, *next))
}

// A peer can reorder a day while a move or insertion waits for approval.
// Resolve the gap without the moving item, just as position does. Recheck
// any proposed leg deletions against both the source and destination.
func approvedPosition(v *changes.View, next core.Record, removed []core.Record, after *string) string {
	date := next.Data.String("date")
	rows := schedule.Items(v, date)
	old, moving := v.Get("item", next.ID)
	if moving {
		if moveStays(v, next.Data, date) != nil {
			return ""
		}
		rows = slices.DeleteFunc(rows, func(r core.Record) bool { return r.ID == next.ID })
	}
	at := insertionIndex(rows, next, after)
	if at < 0 {
		return ""
	}
	left, right := neighbors(rows, at)
	for _, leg := range removed {
		from, to := leg.Data.String("from_item_id"), leg.Data.String("to_item_id")
		if leg.Data.String("date") == date && from == left.ID && to == right.ID {
			continue
		}
		if moving && leg.Data["date"] == old.Data["date"] &&
			(from == next.ID && (leg.Data["date"] != date || to != right.ID) ||
				to == next.ID && (leg.Data["date"] != date || from != left.ID)) {
			continue
		}
		return ""
	}
	return between(left.Data.String("sort"), right.Data.String("sort"))
}

func insertionIndex(others []core.Record, next core.Record, after *string) int {
	if after != nil {
		if *after == "" {
			return 0
		}
		for i, r := range others {
			if r.ID == *after {
				return i + 1
			}
		}
		return -1
	}
	// A manual move can put a later clock before a matching one. The
	// last tie takes precedence over the first gap. Custom periods follow
	// even manually displaced clocks, and a new untimed item always appends.
	untimed := schedule.Start(next) == ""
	at := len(others)
	for i, r := range slices.Backward(others) {
		order := schedule.TimeOrder(r, next)
		if order == 0 || untimed && order < 0 {
			return i + 1
		}
		if order > 0 {
			at = i
		}
	}
	return at
}

func neighbors(rows []core.Record, at int) (left, right core.Record) {
	if at > 0 {
		left = rows[at-1]
	}
	if at < len(rows) {
		right = rows[at]
	}
	return left, right
}

func gap(rows []core.Record, at int) string {
	left, right := neighbors(rows, at)
	return between(left.Data.String("sort"), right.Data.String("sort"))
}

// Choose the first base-36 digit with room on both sides. When bounds
// differ by one digit, following the lower prefix frees the upper bound.
// Empty bounds mean the start or end of the day. An empty result asks for
// fresh spacing, including when keys tie or the upper key ends in zeroes.
func between(lo, hi string) string {
	const digits = "0123456789abcdefghijklmnopqrstuvwxyz"
	var key strings.Builder
	for i := range maxKeyLength {
		a, b := 0, len(digits)
		if i < len(lo) {
			a = strings.IndexByte(digits, lo[i])
		}
		if hi != "" {
			if i == len(hi) {
				return ""
			}
			b = strings.IndexByte(digits, hi[i])
		}
		if a < 0 || b < a {
			return ""
		}
		if b-a > 1 {
			key.WriteByte(digits[(a+b)/2])
			return key.String()
		}
		key.WriteByte(digits[a])
		if a < b {
			hi = ""
		}
	}
	return ""
}

// Shift leftward rows from the left edge, then rightward rows from the
// right edge. No intermediate move changes adjacency, even during undo.
func respace(ed *changes.Editor, rows []core.Record) error {
	for _, forward := range []bool{true, false} {
		for j := range rows {
			i := j
			if !forward {
				i = len(rows) - 1 - j
			}
			r := rows[i]
			key := fmt.Sprintf("%04d", (i+1)*20)
			old := r.Data.String("sort")
			if old == key || (key < old) != forward {
				continue
			}
			if err := setSort(ed, &rows[i], key); err != nil {
				return diagnostic.At("itinerary", "space timeline keys", err)
			}
		}
	}
	return nil
}

// All rows come from a detached timeline. The editor keeps its own before-image.
func setSort(ed *changes.Editor, r *core.Record, key string) error {
	r.Data["sort"] = key
	next, err := ed.Move(*r, &r.Version, r.Data)
	*r = next
	return err
}
