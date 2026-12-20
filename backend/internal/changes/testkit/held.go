package testkit

import (
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Propose constructs a single held update for decision endpoint tests.
// It deliberately does not apply a change or create an automatic AI group.
func (f *Fixture) Propose(current core.Record, field string, value any) string {
	now := time.Now().UTC()
	id := core.NewID()
	next := core.Clone(current)
	next.Data[field] = value
	f.Image.Groups[id] = &state.Group{ID: id, BookID: f.BookID, MemberID: f.Actor.MemberID, UserID: f.Actor.UserID, Via: core.MCP, ConnectionID: core.NewID(), ClientName: "mock", Status: "held", CreatedAt: now, UpdatedAt: now,
		Pending: []state.Operation{{ID: core.NewID(), GroupID: id, Seq: 1, Action: "update", Before: &current, After: next,
			Fields: []core.Data{{"name": field, "before": current.Data[field], "after": value}}}}}
	return id
}
