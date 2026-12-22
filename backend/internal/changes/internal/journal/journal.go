// Package journal projects a book's history for an already authorized reader.
package journal

import (
	"cmp"
	"slices"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// View is scoped to one transaction. Status filters only the activity list.
type View struct {
	Image  *state.Image
	Actor  core.Actor
	BookID string
	Now    time.Time
	Status string
}

func (v View) readable(r core.Record) bool {
	return r.BookID == v.BookID && (r.PrivateTo == "" || r.PrivateTo == v.Actor.UserID)
}

// Visible checks both sides of an edit and the current owner, even when the
// current version is a tombstone. A proposed creation has no current record.
func (v View) Visible(op state.Operation) bool {
	if !v.readable(op.After) || op.Before != nil && !v.readable(*op.Before) {
		return false
	}
	current, exists := v.Image.Records[op.After.Key]
	return !exists || v.readable(current)
}

func operations(g *state.Group) []state.Operation {
	if g.Status == "held" || g.Status == "discarded" {
		return g.Pending
	}
	return g.Ops
}

// StatusOf hides private reversals as well as their content. In particular,
// filtering a page by status must agree with the status on each visible row.
func (v View) StatusOf(g *state.Group) string {
	if g == nil || g.BookID != v.BookID {
		return ""
	}
	src := operations(g)
	visible, reversed := 0, 0
	for _, op := range src {
		if v.Visible(op) {
			visible++
			if v.Image.Reversed[op.ID] != "" {
				reversed++
			}
		}
	}
	switch {
	case visible == 0:
		return ""
	case visible == len(src) || g.Status == "held" || g.Status == "discarded":
		return g.Status
	case reversed == 0:
		return "applied"
	case reversed == visible:
		return "reverted"
	default:
		return "partially_reverted"
	}
}

// Detail returns every visible operation. Private and missing groups are
// indistinguishable, including groups with no public operations left.
func (v View) Detail(id string) (core.Data, error) {
	g := v.Image.Groups[id]
	if g == nil || g.BookID != v.BookID {
		return nil, &core.Error{Code: core.NotFound}
	}
	out := v.group(g, false)
	if out == nil {
		return nil, &core.Error{Code: core.NotFound}
	}
	return out, nil
}

// Matches applies a status filter to the visible subset, never to the
// persisted status of a group that can include private operations.
func (v View) Matches(g *state.Group) bool {
	status := v.StatusOf(g)
	return status != "" && (v.Status == "" || v.Status == status)
}

// ValidStatus recognizes the optional activity filter before it reaches SQL.
func ValidStatus(status string) bool {
	switch status {
	case "", "applied", "held", "discarded", "reverted", "partially_reverted":
		return true
	}
	return false
}

// List filters before pagination so neither the count nor the cursor hints
// at the presence of another reader's private changes.
func (v View) List(cursor string, limit int) (core.Data, error) {
	if !ValidStatus(v.Status) {
		return nil, &core.Error{Code: core.NotFound}
	}
	var rows []row
	for _, g := range v.Image.Groups {
		if v.Matches(g) {
			rows = append(rows, row{g.ID, g.CreatedAt})
		}
	}
	return page(rows, cursor, limit, func(id string) core.Data {
		return v.group(v.Image.Groups[id], true)
	})
}

// PreviewLimit applies after visibility filtering.
const PreviewLimit = 20

// VisibleOperations returns the visible subset in operation sequence order.
func (v View) VisibleOperations(g *state.Group) []*state.Operation {
	src := operations(g)
	visible := make([]*state.Operation, 0, len(src))
	for i := range src {
		if v.Visible(src[i]) {
			visible = append(visible, &src[i])
		}
	}
	slices.SortStableFunc(visible, func(a, b *state.Operation) int { return cmp.Compare(a.Seq, b.Seq) })
	return visible
}

func (v View) group(g *state.Group, preview bool) core.Data {
	visible := v.VisibleOperations(g)
	count := len(visible)
	if count == 0 {
		return nil
	}
	if preview && count > PreviewLimit {
		visible = visible[:PreviewLimit]
	}
	ops := make([]core.Data, len(visible))
	for i, op := range visible {
		ops[i] = v.operation(*op)
	}
	out := header(g, count == len(operations(g)))
	out["book_id"], out["status"], out["pre_snapshot_id"] = g.BookID, v.StatusOf(g), nullable(g.PreSnapshotID)
	out["op_count"], out["ops"] = count, ops
	return out
}

// Comparison returns only the attribution of a group with a visible, applied
// operation. Do not materialize the group's fields just to show its heading.
func (v View) Comparison(id string) core.Data {
	g := v.Image.Groups[id]
	if g == nil || g.BookID != v.BookID || g.Status == "held" || g.Status == "discarded" {
		return nil
	}
	visible := 0
	for _, op := range g.Ops {
		if v.Visible(op) {
			visible++
		}
	}
	if visible == 0 {
		return nil
	}
	out := header(g, visible == len(g.Ops))
	out["via_ai"] = g.Via == core.MCP
	return out
}

// A summary may describe any operation, including one not shown to this reader.
func header(g *state.Group, allVisible bool) core.Data {
	actor := core.Data{"member_id": g.MemberID, "via": string(g.Via), "ai_connection_id": nil, "client_name": nil}
	var summary any
	if g.Via == core.MCP {
		actor["ai_connection_id"], actor["client_name"] = nullable(g.ConnectionID), nullable(g.ClientName)
		if g.Summary != nil && allVisible {
			summary = nullable(*g.Summary)
		}
	}
	return core.Data{"id": g.ID, "created_at": g.CreatedAt.UTC(), "actor": actor, "summary": summary}
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
