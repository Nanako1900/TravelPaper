package history

import (
	"cmp"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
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
	case "day", "item", "leg":
		return "itinerary"
	default:
		return category[kind]
	}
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
	diff = slices.DeleteFunc(diff, func(d difference) bool { return !selected[scope(d.key.Kind)] })
	slices.SortStableFunc(diff, func(a, b difference) int {
		return cmp.Compare(order(a), order(b))
	})
	r, err := newRestoration(ed, s.ID, selected["ledger"] && len(diff) > 0)
	if err != nil {
		return changes.Result{}, err
	}
	if err = r.restore(diff); err != nil {
		return changes.Result{}, err
	}
	return r.result(), nil
}

// Remove dependent rows before their targets. In the other direction,
// restore items first, followed by bookings, legs and purchases. The inverse
// journal will naturally traverse those dependencies in the opposite order.
func order(d difference) int {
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
		start := r.restored
		blocked := pending[:0]
		for _, d := range pending {
			reason, err := r.apply(d, "")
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
		if start == r.restored {
			for _, d := range blocked {
				r.skip(d.key, "referenced")
			}
			break
		}
		pending = blocked
	}
	return nil
}
