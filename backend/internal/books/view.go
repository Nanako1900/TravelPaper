package books

import (
	"io/fs"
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
	dates, err := validate(book.Data)
	if err != nil {
		return nil
	}
	return render(v, book, dates)
}

func render(v *changes.View, book core.Record, dates calendar) core.Data {
	d := book.Data
	today := v.Now.In(dates.zone).Format(time.DateOnly)
	phase := "during"
	if today < d.String("start_date") {
		phase = "before"
	} else if today > d.String("end_date") {
		phase = "after"
	}
	book.Data = core.Data{
		"title": d["title"], "start_date": d["start_date"], "end_date": d["end_date"],
		"timezone": d["timezone"], "local_currency": d["local_currency"], "settle_currency": d["settle_currency"],
		"cover_photo_id": d["cover_photo_id"], "archived": d["archived"], "phase": phase,
		"baseline": history.Baseline(v), "me": v.Actor.MemberID, "pending_deletion": nil,
	}
	if p := core.Object(d["pending_deletion"]); p != nil {
		book.Data["pending_deletion"] = core.Data{
			"requested_by_member_id": p["requested_by_member_id"], "requested_at": p["requested_at"],
		}
	}
	attachments.Include(v, "book", book.ID, book.Data)
	return book.Public()
}

// Entry returns one library entry. Only the library includes the deletion
// timestamp and a compact card for each active member and the recovery owner.
func Entry(v *changes.View) (core.Data, error) {
	book := v.Book()
	dates, err := validate(book.Data)
	if err != nil {
		return nil, diagnostic.At("books", "read book settings", fs.ErrInvalid)
	}
	out := render(v, book, dates)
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
		m := v.Render(row)
		cards = append(cards, core.Data{
			"id": m["id"], "name": m["name"], "color": m["color"],
			"claimed": m["claimed"], "avatar_url": m["avatar_url"],
		})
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
	dates, err := validate(book.Data)
	if err != nil {
		return nil, diagnostic.At("books", "read book settings", fs.ErrInvalid)
	}
	rows := members.Ordered(v, true)
	people := make([]core.Data, 0, len(rows))
	for _, row := range rows {
		people = append(people, v.Render(row))
	}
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
		"book": render(v, book, dates), "members": people, "days": summaries,
		"counts": core.Data{"inbox": len(attachments.Inbox(v)), "bookings_todo": todo, "bookings_total": total},
	}, nil
}
