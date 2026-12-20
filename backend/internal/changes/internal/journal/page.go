package journal

import (
	"cmp"
	"slices"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

type row struct {
	id string
	at time.Time
}

// Cursors name the last visible row, never an offset into unfiltered data.
// The two GET endpoints use 404 for unavailable pages and don't declare 400.
func page(rows []row, cursor string, limit int, project func(string) core.Data) (core.Data, error) {
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 100 || cursor != "" && !core.ValidID(cursor) {
		return nil, &core.Error{Code: core.NotFound}
	}
	slices.SortFunc(rows, func(a, b row) int {
		return cmp.Or(b.at.Compare(a.at), cmp.Compare(b.id, a.id))
	})
	if cursor != "" {
		i := slices.IndexFunc(rows, func(r row) bool { return r.id == cursor })
		if i < 0 {
			return nil, &core.Error{Code: core.NotFound}
		}
		rows = rows[i+1:]
	}
	var next any
	if len(rows) > limit {
		rows = rows[:limit]
		next = rows[limit-1].id
	}
	items := make([]core.Data, len(rows))
	for i, r := range rows {
		items[i] = project(r.id)
	}
	return core.Data{"items": items, "next_cursor": next}, nil
}

// TrashKind is the set of entities that can be restored by trash_id.
func TrashKind(kind string) bool {
	switch kind {
	case "item", "leg", "booking", "expense", "page", "attachment":
		return true
	}
	return false
}

func (v View) validTrash(t state.Trash) bool {
	if t.BookID != v.BookID || !TrashKind(t.Key.Kind) || t.DeletedAt.After(v.Now) || !v.Now.Before(t.ExpiresAt) {
		return false
	}
	r, ok := v.Image.Records[t.Key]
	return ok && v.readable(r) && r.Key == t.Key && r.Version == t.Version &&
		r.DeletedAt != nil && r.DeletedAt.Equal(t.DeletedAt)
}

// Trash returns only unexpired entries matching the current deletion.
func (v View) Trash(cursor string, limit int) (core.Data, error) {
	var rows []row
	for _, t := range v.Image.Trash {
		if v.validTrash(t) {
			rows = append(rows, row{t.ID, t.DeletedAt})
		}
	}
	return page(rows, cursor, limit, func(id string) core.Data {
		t := v.Image.Trash[id]
		return core.Data{
			"id": t.ID, "entity": t.Key.Kind, "entity_id": t.Key.ID, "title": title(v.Image.Records[t.Key]),
			"deleted_at": t.DeletedAt.UTC(), "expires_at": t.ExpiresAt.UTC(), "deleted_by_member_id": nullable(t.MemberID),
		}
	})
}
