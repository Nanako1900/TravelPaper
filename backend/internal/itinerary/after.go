package itinerary

import (
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// The absence of after requests chronological placement. An explicit null
// requests the first slot, even when the item has a precise time.
func positionNew(ed *changes.Editor, next *core.Record, input core.Data) error {
	raw, supplied := input["after"]
	if !supplied {
		return position(ed, next, nil)
	}
	after := input.String("after")
	if raw != nil && !core.ValidID(after) {
		return core.Invalid("after")
	}
	if err := position(ed, next, &after); err != nil {
		return err
	}
	ed.NoteInsertAfter(next.ID, after)
	return nil
}
