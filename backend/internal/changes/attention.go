package changes

import (
	"context"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// ReadAttention visits one accessible book, or every active membership if
// no book was specified. The projection cannot be used for ordinary reads.
func (e *Engine) ReadAttention(ctx context.Context, actor core.Actor, book string, visit func(*View) error) error {
	policy := Policy{HumanOnly: true, readPlan: state.ReadPlan{Attention: true}}
	if book == "" {
		return e.visitBooks(ctx, actor, policy, visit)
	}
	return e.read(ctx, actor, book, policy, visit)
}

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
	if s := v.latestFinal(true); s != nil && s.MemberID != v.Actor.MemberID && s.CreatedAt.After(since) {
		final = v.snapshot(s, s)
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
