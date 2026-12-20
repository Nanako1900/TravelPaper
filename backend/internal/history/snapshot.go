// Package history compares visible versions of a book and restores selected
// content through the same change engine and replay guards as ordinary undo.
package history

import (
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

// Register binds snapshot commands for both web and MCP.
func Register(e *changes.Engine) {
	either := changes.Policy{Snapshots: true, NoAppend: true}
	web := changes.Policy{Snapshots: true, NoAppend: true, HumanOnly: true}
	e.Register("createSnapshot", either, save)
	e.Register("setFinalSnapshot", web, save)
	e.Register("restoreSnapshot", web, restoreSnapshot)
	e.Register("restoreDifference", either, restoreDifference)
}

func save(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	if c.Version != nil {
		return changes.Result{}, core.Invalid("If-Match")
	}
	var final bool
	if c.Name == "createSnapshot" {
		if c.Target != "" || len(c.Input) != 0 && !fields.Only(c.Input, "name", "final") {
			return changes.Result{}, core.Invalid("body")
		}
		if value, present := c.Input["final"]; present {
			var ok bool
			if final, ok = value.(bool); !ok {
				return changes.Result{}, core.Invalid("final")
			}
		}
	} else {
		if len(c.Input) > 0 && !fields.Only(c.Input, "name") {
			return changes.Result{}, core.Invalid("body")
		}
		if !core.ValidID(c.Target) {
			return changes.Result{}, &core.Error{Code: core.NotFound}
		}
	}
	if name, supplied := c.Input["name"]; (supplied || c.Name == "createSnapshot") && !fields.Text(name, 80) {
		return changes.Result{}, core.Invalid("name")
	}
	s, err := ed.SaveSnapshot(c.Input.String("name"), c.Target, final)
	if err != nil {
		return changes.Result{}, err
	}
	count := 0
	if s.CurrentFinal {
		count = len(differences(ed.View, document(s.View), document(ed.View)))
	}
	return changes.Result{Status: 201, Body: metadata(s, count)}, nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func metadata(s changes.Snapshot, count int) core.Data {
	var name any
	if s.Name != nil {
		name = *s.Name
	}
	return core.Data{
		"id": s.ID, "book_id": s.View.BookID, "created_at": s.CreatedAt.UTC(),
		"kind": s.Kind, "name": name, "created_by_member_id": nullable(s.MemberID),
		"change_set_id": nullable(s.GroupID), "is_current_final": s.CurrentFinal, "diff_to_now": count,
	}
}

// List pages by the last visible snapshot ID. The view must come from
// ReadSnapshots, which reads both the page and its current contents together.
func List(v *changes.View, cursor string, limit int) (core.Data, error) {
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 100 || cursor != "" && !core.ValidID(cursor) {
		return nil, &core.Error{Code: core.NotFound}
	}
	snapshots := v.Snapshots()
	if cursor != "" {
		index := slices.IndexFunc(snapshots, func(s changes.Snapshot) bool { return s.ID == cursor })
		if index < 0 {
			return nil, &core.Error{Code: core.NotFound}
		}
		snapshots = snapshots[index+1:]
	}
	var next any
	if len(snapshots) > limit {
		snapshots = snapshots[:limit]
		next = snapshots[limit-1].ID
	}
	now := document(v)
	items := make([]core.Data, len(snapshots))
	for i, s := range snapshots {
		items[i] = metadata(s, len(differences(v, document(s.View), now)))
	}
	return core.Data{"items": items, "next_cursor": next}, nil
}
