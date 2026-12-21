package history

import (
	"cmp"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

func scopes(body core.Data) (map[string]bool, error) {
	if len(body) == 0 {
		return map[string]bool{"itinerary": true, "bookings": true, "pages": true}, nil
	}
	if !fields.Only(body, "scopes") {
		return nil, core.Invalid("body")
	}
	values, ok := core.Clone[any](body["scopes"]).([]any)
	if !ok || len(values) < 1 || len(values) > 4 {
		return nil, core.Invalid("scopes")
	}
	selected := map[string]bool{}
	for _, value := range values {
		name, _ := value.(string)
		switch name {
		case "itinerary", "bookings", "pages", "ledger":
			if selected[name] {
				return nil, core.Invalid("scopes")
			}
			selected[name] = true
		default:
			return nil, core.Invalid("scopes")
		}
	}
	return selected, nil
}

func scope(kind string) string {
	switch kind {
	case "book", "day", "item", "candidate", "leg":
		return "itinerary"
	default:
		return category[kind]
	}
}

// A filing can change scope after it is returned to the inbox and filed
// again. Moving it back requires both destinations to be selected. A file
// that was only ever in the inbox has no bulk restore scope.
func (d difference) selected(scopes map[string]bool) bool {
	if d.key.Kind != "attachment" {
		return scopes[scope(d.key.Kind)]
	}
	before, after := fileTarget(d.before), fileTarget(d.after)
	return (before.Kind != "" || after.Kind != "") &&
		(before.Kind == "" || scopes[scope(before.Kind)]) &&
		(after.Kind == "" || scopes[scope(after.Kind)])
}

func restoreSnapshot(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	if c.Version != nil {
		return changes.Result{}, core.Invalid("If-Match")
	}
	selected, err := scopes(c.Input)
	if err != nil {
		return changes.Result{}, err
	}
	s, err := ed.Snapshot(c.Target)
	if err != nil {
		return changes.Result{}, err
	}
	diff := differences(ed.View, document(s.View), document(ed.View))
	diff = slices.DeleteFunc(diff, func(d difference) bool { return !d.selected(selected) })
	slices.SortStableFunc(diff, func(a, b difference) int {
		return cmp.Compare(order(a), order(b))
	})
	r, err := newRestoration(ed, s.ID, slices.ContainsFunc(diff, difference.sharedLedger))
	if err != nil {
		return changes.Result{}, err
	}
	r.relink = selected["itinerary"] && selected["bookings"]
	if err = r.restore(diff); err != nil {
		return changes.Result{}, err
	}
	if selected["itinerary"] && ed.CanRestoreFiles() {
		if err = r.selectPhotos(s.View); err != nil {
			return changes.Result{}, err
		}
	}
	return r.result(), nil
}

// Remove dependent rows before their targets. In the other direction,
// restore items first, followed by bookings, legs and purchases. The inverse
// journal will naturally traverse those dependencies in the opposite order.
func order(d difference) int {
	if d.key.Kind == "attachment" {
		if fileTarget(d.before).Kind == "" {
			return -1
		}
		return 7
	}
	if d.before.ID == "" {
		switch d.key.Kind {
		case "leg", "expense":
			return 0
		case "booking":
			return 1
		case "item":
			return 3
		}
	}
	switch d.key.Kind {
	case "booking":
		if d.before.Data["item_id"] == nil {
			return 2
		}
		return 5
	case "leg", "expense":
		return 6
	default:
		return 4
	}
}

// A reassigned booking may have to wait until its original item is back;
// deleting the replacement item must then wait for that booking to move.
// Retry only dependencies and stop as soon as a pass makes no progress.
func (r *restoration) restore(pending []difference) error {
	for len(pending) > 0 {
		start := r.operations
		blocked := pending[:0]
		triedMoves := false
		for _, d := range pending {
			// A photo can depend on its parent's restored item type. Try
			// connected moves before applying any saved file destinations.
			if !triedMoves && d.key.Kind == "attachment" && fileTarget(d.before).Kind != "" {
				if err := r.restoreOrders(blocked); err != nil {
					return err
				}
				triedMoves = true
			}
			reason, err := r.applyWithBooking(d)
			if err != nil {
				return err
			}
			switch reason {
			case "referenced":
				blocked = append(blocked, d)
			case "":
			default:
				r.skip(d.key, reason)
			}
		}
		if !triedMoves && start == r.operations {
			if err := r.restoreOrders(blocked); err != nil {
				return err
			}
		}
		if start == r.operations {
			for _, d := range blocked {
				r.skip(d.key, "referenced")
			}
			break
		}
		pending = blocked
	}
	return nil
}

// A member may have reused the same booking for a different choice. Its
// public item_id can be unchanged, so there may be no booking difference.
func (r *restoration) applyWithBooking(d difference) (string, error) {
	if r.relink && d.key.Kind == "item" && d.before.ID != "" && d.after.ID != "" &&
		d.before.Data.String("chosen_candidate_id") != d.after.Data.String("chosen_candidate_id") {
		if b, ok := schedule.Linked(r.ed.View, d.key.ID); ok {
			deferCover := r.ed.CanRestoreFiles() && r.ed.MissingPrimary(d.before)
			done, err := r.ed.RestoreBookedChoice(r.source, d.key.ID, b.ID, deferCover)
			if err != nil {
				return skipReason(err)
			}
			if done {
				r.count(d.key)
				r.count(b.Key)
				if deferCover {
					r.photos = append(r.photos, d.key)
				}
				return "", nil
			}
		}
	}
	return r.applySnapshot(d)
}

// Two adjacent pairs may trade places without losing either internal
// leg. Neither pair can move one item at a time. Retry those dependencies
// by date. On success their next ordinary pass finishes any deferred
// cover selections, leaving the live cover alone if the file expired.
func (r *restoration) restoreOrders(blocked []difference) error {
	byDate := make(map[string][]string)
	var dates []string
	for _, d := range blocked {
		date := d.before.Data.String("date")
		if d.key.Kind != "item" || date == "" || date != d.after.Data.String("date") ||
			d.before.Data.String("sort") == d.after.Data.String("sort") {
			continue
		}
		if byDate[date] == nil {
			dates = append(dates, date)
		}
		byDate[date] = append(byDate[date], d.key.ID)
	}
	for _, date := range dates {
		applied, err := r.ed.RestoreItemOrder(r.source, date, byDate[date])
		if err != nil {
			return err
		}
		if applied {
			for _, id := range byDate[date] {
				r.count(core.Key{Kind: "item", ID: id})
			}
		}
	}
	return nil
}
