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
	if stay := core.Object(item.Data["stay"]); stay != nil {
		if err := shiftStay(ed.View, stay, date); err != nil {
			return changes.Result{}, err
		}
	}
	if err := moveOptions(ed.View, item.Data, date); err != nil {
		return changes.Result{}, err
	}
	item.Data["date"] = date
	if err := position(ed, &item, &after); err != nil {
		return changes.Result{}, err
	}
	next, err := ed.Move(item, &item.Version, item.Data)
	if err != nil {
		return changes.Result{}, diagnostic.At("itinerary", "move item", err)
	}
	return saved(ed, next, nil, 200)
}

func shiftStay(v *changes.View, stay core.Data, date string) error {
	// Count calendar nights at UTC midnight, independent of DST and device zone.
	in, inErr := time.Parse(time.DateOnly, stay.String("check_in_date"))
	out, outErr := time.Parse(time.DateOnly, stay.String("check_out_date"))
	start, startErr := time.Parse(time.DateOnly, date)
	if inErr != nil || outErr != nil || startErr != nil || !in.Before(out) || out.After(in.AddDate(0, 0, 365)) {
		return diagnostic.At("itinerary", "read stay dates", fs.ErrInvalid)
	}
	end := start.Add(out.Sub(in)).Format(time.DateOnly)
	if !schedule.InBook(v, end) {
		return core.Rule("date_outside_book")
	}
	stay["check_in_date"], stay["check_out_date"] = date, end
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
	return clearDisplaced(ed, *next)
}

// A peer can reorder a day while an insertion waits for approval. Sort
// keys can change or be reused. Only delete a previously checked leg if
// its endpoints still bracket the new item, including the two open ends.
func approvedPosition(v *changes.View, next core.Record, removed []core.Record, after *string) string {
	date := next.Data.String("date")
	rows := schedule.Items(v, date)
	at := insertionIndex(rows, next, after)
	if at < 0 {
		return ""
	}
	var from, to string
	if at > 0 {
		from = rows[at-1].ID
	}
	if at < len(rows) {
		to = rows[at].ID
	}
	for _, leg := range removed {
		if leg.Data.String("date") != date || leg.Data.String("from_item_id") != from || leg.Data.String("to_item_id") != to {
			return ""
		}
	}
	return gap(rows, at)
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

func gap(rows []core.Record, at int) string {
	var lo, hi string
	if at > 0 {
		lo = rows[at-1].Data.String("sort")
	}
	if at < len(rows) {
		hi = rows[at].Data.String("sort")
	}
	return between(lo, hi)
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
			updated, err := ed.Move(r, &r.Version, fields.Merge(r.Data, core.Data{"sort": key}))
			if err != nil {
				return diagnostic.At("itinerary", "space timeline keys", err)
			}
			rows[i] = updated
		}
	}
	return nil
}
