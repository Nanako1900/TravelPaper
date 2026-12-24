package storage

import (
	"slices"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Even if an inverse operation restores a binding in place, it cannot
// restore the account's former grants. This does not authorize the undo.
func TestUndoMemberRemovalClearsOldScope(t *testing.T) {
	user := core.NewID()
	member := func(status string) core.Record {
		return core.Record{Key: core.Key{Kind: "member"}, Data: core.Data{"status": status, "_user_id": user}}
	}
	removed := member("removed")
	undo := state.Operation{Before: &removed, After: member("active")}
	if got := changedMemberships([]state.Operation{undo}); !slices.Equal(got, []string{user}) {
		t.Fatal("restored membership did not invalidate the old scope")
	}
}
