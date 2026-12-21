package books

import (
	"cmp"
	"context"
	"io/fs"
	"slices"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/days"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/history"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
)

func project(v *changes.View, book core.Record) core.Data {
	zone, err := ValidateSettings(book.Data)
	if err != nil {
		return nil
	}
	d := book.Data
	today := v.Now.In(zone).Format(time.DateOnly)
	phase := "during"
	if today < d.String("start_date") {
		phase = "before"
	} else if today > d.String("end_date") {
		phase = "after"
	}
	book.Data = d.Pick(editable...)
	book.Data["archived"], book.Data["phase"] = d["archived"], phase
	book.Data["baseline"], book.Data["me"] = history.Baseline(v), v.Actor.MemberID
	book.Data["pending_deletion"] = members.Approval(d["pending_deletion"])
	attachments.Include(v, "book", book.ID, book.Data)
	return book.Public()
}

// Entry returns one library entry. Only the library includes the deletion
// timestamp and a compact card for each active member and the recovery owner.
func Entry(v *changes.View) (core.Data, error) {
	book := v.Book()
	out := project(v, book)
	if out == nil {
		return nil, diagnostic.At("books", "read book settings", fs.ErrInvalid)
	}
	out["deleted_at"] = nil
	if book.DeletedAt != nil {
		out["deleted_at"] = book.DeletedAt.UTC().Format(time.RFC3339Nano)
	}
	rows := members.Ordered(v, false)
	cards := make([]core.Data, 0, len(rows))
	for _, row := range rows {
		if row.Data.String("status") != "active" && row.ID != v.Actor.MemberID {
			continue
		}
		cards = append(cards, v.Render(row).Pick("id", "name", "color", "claimed", "avatar_url"))
	}
	out["members"] = cards
	return out, nil
}

// Overview is restricted to live books even if called from a library visit.
func Overview(v *changes.View) (core.Data, error) {
	book, ok := v.Get("book", v.BookID)
	if !ok {
		return nil, &core.Error{Code: core.NotFound}
	}
	out := project(v, book)
	if out == nil {
		return nil, diagnostic.At("books", "read book settings", fs.ErrInvalid)
	}
	people := v.RenderAll(members.Ordered(v, true))
	summaries, err := days.List(v)
	if err != nil {
		return nil, err
	}
	todo, total := 0, 0
	for _, r := range v.List("booking") {
		switch r.Data.String("status") {
		case "todo":
			todo++
			total++
		case "booked":
			total++
		case "dropped":
		default:
			return nil, diagnostic.At("books", "count bookings", fs.ErrInvalid)
		}
	}
	return core.Data{
		"book": out, "members": people, "days": summaries,
		"counts": core.Data{"inbox": len(attachments.Inbox(v)), "bookings_todo": todo, "bookings_total": total},
	}, nil
}

// Library shares visibility and sort order across REST and MCP. Only web
// sessions receive recovery cards for deleted books.
func Library(ctx context.Context, e *changes.Engine, actor core.Actor) ([]core.Data, error) {
	rows := []core.Data{}
	times := map[string]time.Time{}
	err := e.Books(ctx, actor, false, func(v *changes.View) error {
		b := v.Book()
		if b.DeletedAt != nil && actor.Via != core.Web {
			return nil
		}
		d, err := Entry(v)
		if err != nil {
			return err
		}
		times[v.BookID] = b.UpdatedAt
		rows = append(rows, d)
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(rows, func(a, b core.Data) int {
		x, y := a.String("id"), b.String("id")
		return cmp.Or(times[y].Compare(times[x]), cmp.Compare(y, x))
	})
	return rows, nil
}
