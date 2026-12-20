package changes

import (
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
)

// MyHeld returns only groups on which this account can make a decision.
// Reclaiming another person's member ID does not transfer approval rights.
func (v *View) MyHeld() []string {
	var out []string
	for _, g := range v.image.Groups {
		if g.UserID == v.Actor.UserID && g.MemberID == v.Actor.MemberID && v.journal().StatusOf(g) == "held" {
			out = append(out, g.ID)
		}
	}
	return out
}

// RecentHistory returns the current final and the newest visible whole-book
// restore by a peer. The pre-restore snapshot links a group to the restore
// without new event rows or guesses based on coincident timestamps.
func (v *View) RecentHistory() (final Snapshot, groupID, memberID string) {
	since := v.Now.Add(-7 * 24 * time.Hour)
	if s, ok := v.Final(); ok && s.MemberID != v.Actor.MemberID && s.CreatedAt.After(since) {
		final = s
	}
	var last *state.Group
	j := v.journal()
	for _, g := range v.image.Groups {
		if !g.Restored || g.MemberID == v.Actor.MemberID || !g.CreatedAt.After(since) {
			continue
		}
		if status := j.StatusOf(g); status != "applied" && status != "partially_reverted" {
			continue
		}
		if last == nil || g.CreatedAt.After(last.CreatedAt) || g.CreatedAt.Equal(last.CreatedAt) && g.ID > last.ID {
			last = g
		}
	}
	if last != nil {
		groupID, memberID = last.ID, last.MemberID
	}
	return final, groupID, memberID
}
