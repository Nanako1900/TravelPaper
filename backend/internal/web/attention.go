package web

import (
	"cmp"
	"io/fs"
	"net/http"
	"slices"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
	"github.com/Nanako1900/TravelPaper/backend/internal/rules"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

func (a API) attention(r *http.Request) (server.Result, error) {
	p, err := a.principal(r)
	if err != nil {
		return server.Result{}, err
	}
	if p.Actor.Via != core.Web {
		return server.Result{}, &core.Error{Code: core.HumanOnly}
	}
	q := r.URL.Query()
	filter := q.Get("book_id")
	if q.Has("book_id") && (len(q["book_id"]) != 1 || !core.ValidID(filter)) {
		return server.Result{}, core.Invalid("book_id")
	}
	var rows []core.Data
	openings, err := a.Engine.Openings(r.Context(), p.Actor)
	if err != nil {
		return server.Result{}, err
	}
	for group, book := range openings {
		if filter == "" || filter == book {
			rows = append(rows, alert(&changes.View{BookID: book}, "held_change_set", "change_set", group, nil, nil, nil))
		}
	}
	collect := func(v *changes.View) error {
		b := v.Book()
		if b.DeletedAt != nil {
			return nil
		}
		alerts, alertErr := attentionFor(v)
		if alertErr != nil {
			return alertErr
		}
		rows = append(rows, alerts...)
		return nil
	}
	switch {
	case filter == "":
		err = a.Engine.Books(r.Context(), p.Actor, true, collect)
	case len(rows) == 0:
		// An opening belongs to its proposer and has no book yet. For
		// anything else, check membership before loading that book alone.
		err = a.Engine.ReadHistory(r.Context(), p.Actor, filter, collect)
	}
	if err != nil {
		return server.Result{}, err
	}
	slices.SortFunc(rows, func(a, b core.Data) int {
		return cmp.Or(cmp.Compare(cmp.Or(a.String("date"), "~"), cmp.Or(b.String("date"), "~")), cmp.Compare(alertKey(a), alertKey(b)))
	})
	data, err := page(r, rows, alertKey)
	return server.Result{Body: data}, err
}

func alertKey(a core.Data) string {
	target := core.Object(a["target"])
	return target.String("id") + "." + a.String("kind") + "." + target.String("book_id")
}

func alert(v *changes.View, kind, target, id string, subject, date, actor any) core.Data {
	return core.Data{"kind": kind, "target": core.Data{"book_id": v.BookID, "type": target, "id": id}, "subject": subject, "date": date, "actor_member_id": actor}
}

func attentionFor(v *changes.View) ([]core.Data, error) {
	var rows []core.Data
	me := v.Actor.MemberID
	for _, id := range v.MyHeld() {
		rows = append(rows, alert(v, "held_change_set", "change_set", id, nil, nil, me))
	}
	b := v.Book()
	if person := core.Object(b.Data["pending_deletion"]).String("requested_by_member_id"); person != "" && person != me {
		rows = append(rows, alert(v, "approval_needed", "book", v.BookID, b.Data["title"], nil, person))
	}
	for _, m := range members.Ordered(v, true) {
		if person := core.Object(m.Data["pending_removal"]).String("requested_by_member_id"); person != "" && person != me && m.ID != me {
			rows = append(rows, alert(v, "approval_needed", "member", m.ID, m.Data["name"], nil, person))
		}
	}
	if b.Data.Bool("archived") {
		return rows, nil
	}
	final, restored, by := v.RecentHistory()
	if final.ID != "" {
		rows = append(rows, alert(v, "final_set", "snapshot", final.ID, final.Name, nil, final.MemberID))
	}
	if restored != "" {
		rows = append(rows, alert(v, "restored", "change_set", restored, nil, nil, by))
	}
	rows = append(rows, ledgerAttention(v)...)
	if inbox := attachments.Inbox(v); len(inbox) > 0 {
		pending := alert(v, "inbox_pending", "attachment", inbox[0].String("id"), nil, nil, nil)
		pending["count"] = len(inbox)
		rows = append(rows, pending)
	}
	reminders, err := upcoming(v, b.Data.String("timezone"))
	if err != nil {
		return nil, err
	}
	return append(rows, reminders...), nil
}

func upcoming(v *changes.View, zone string) ([]core.Data, error) {
	me := v.Actor.MemberID
	bookings := v.List("booking")
	decisions := slices.DeleteFunc(v.List("item"), func(r core.Record) bool {
		return r.PrivateTo != "" || !core.Undecided(r.Data) || !fields.Date(r.Data.String("decide_by"))
	})
	if len(bookings) == 0 && len(decisions) == 0 {
		return nil, nil
	}
	loc, err := time.LoadLocation(zone)
	if zone == "" || err != nil {
		return nil, diagnostic.At("web", "read reminder timezone", fs.ErrInvalid)
	}
	today := v.Now.In(loc)
	first, last := today.Format(time.DateOnly), today.AddDate(0, 0, 3).Format(time.DateOnly)
	var rows []core.Data
	// A missed decision still needs a choice. Keep it visible until the
	// item is decided or its deadline changes.
	for _, item := range decisions {
		if date := item.Data.String("decide_by"); date <= last {
			rows = append(rows, alert(v, "decision_due", "item", item.ID, item.Data["title"], date, nil))
		}
	}
	for _, booking := range bookings {
		d := booking.Data
		if assignee := d.String("assignee_member_id"); assignee != "" && assignee != me {
			continue
		}
		kind, date := "booking_due", d.String("due_date")
		switch d.String("status") {
		case "booked":
			kind, date = "free_cancel_due", d.String("free_cancel_until")
		case "todo":
			if d.String("assignee_member_id") == me {
				if sale := saleAlert(v, d.String("item_id")); sale != nil {
					rows = append(rows, sale)
				}
			}
		default:
			continue
		}
		if date >= first && date <= last {
			rows = append(rows, alert(v, kind, "booking", booking.ID, d["title"], date, nil))
		}
	}
	return rows, nil
}

// The ticket site defines the calendar day, even when the trip spans zones.
// The advance and regular windows are more than three days apart.
func saleAlert(v *changes.View, id string) core.Data {
	item, ok := v.Get("item", id)
	if !ok || item.Data.String("type") != "transport" {
		return nil
	}
	key := core.Object(item.Data["transport"]).String("booking_rule")
	for _, opening := range rules.SaleOpenings(key, item.Data.String("date")) {
		local := v.Now.In(opening.Location())
		date := opening.Format(time.DateOnly)
		if date >= local.Format(time.DateOnly) && date <= local.AddDate(0, 0, 3).Format(time.DateOnly) {
			return alert(v, "sale_opens", "item", item.ID, item.Data["title"], date, nil)
		}
	}
	return nil
}
