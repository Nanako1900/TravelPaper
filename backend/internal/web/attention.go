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
	// Proposed openings are visible to their author without membership.
	if filter == "" || len(rows) == 0 {
		err = a.Engine.ReadAttention(r.Context(), p.Actor, filter, collect)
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
	b := v.Book()
	if b.Data.Bool("archived") {
		return nil, nil
	}
	var rows []core.Data
	me := v.Actor.MemberID
	for _, id := range v.MyHeld() {
		rows = append(rows, alert(v, "held_change_set", "change_set", id, nil, nil, me))
	}
	if person := core.Object(b.Data["pending_deletion"]).String("requested_by_member_id"); person != "" && person != me {
		rows = append(rows, alert(v, "approval_needed", "book", v.BookID, b.Data["title"], nil, person))
	}
	recipients := alertRecipients{me: me, claimed: make(map[string]bool)}
	for _, m := range members.Ordered(v, true) {
		recipients.claimed[m.ID] = core.ValidID(m.Data.String("_user_id"))
		if person := core.Object(m.Data["pending_removal"]).String("requested_by_member_id"); person != "" && person != me && m.ID != me {
			rows = append(rows, alert(v, "approval_needed", "member", m.ID, m.Data["name"], nil, person))
		}
	}
	final, restored, by := v.RecentHistory()
	if final.ID != "" {
		rows = append(rows, alert(v, "final_set", "snapshot", final.ID, final.Name, nil, final.MemberID))
	}
	if restored != "" {
		rows = append(rows, alert(v, "restored", "change_set", restored, nil, nil, by))
	}
	rows = append(rows, ledgerAttention(v, recipients)...)
	if inbox := attachments.Inbox(v); len(inbox) > 0 {
		pending := alert(v, "inbox_pending", "attachment", inbox[0].String("id"), nil, nil, nil)
		pending["count"] = len(inbox)
		rows = append(rows, pending)
	}
	reminders, err := upcoming(v, b.Data, recipients)
	if err != nil {
		return nil, err
	}
	return append(rows, reminders...), nil
}

type alertRecipients struct {
	me      string
	claimed map[string]bool // Only active members are included.
}

// The viewer is already authorized. If the intended recipient cannot
// act, tell every viewer whom the task originally belonged to.
func (a alertRecipients) assign(rows []core.Data, id string, row core.Data) []core.Data {
	if id == a.me {
		return append(rows, row)
	}
	if a.claimed[id] {
		return rows
	}
	row["assignee_member_id"] = nil
	if id != "" {
		row["assignee_member_id"] = id
	}
	return append(rows, row)
}

func upcoming(v *changes.View, book core.Data, recipients alertRecipients) ([]core.Data, error) {
	bookings := v.List("booking")
	decisions := slices.DeleteFunc(v.List("item"), func(r core.Record) bool {
		return r.PrivateTo != "" || !core.Undecided(r.Data) || !fields.Date(r.Data.String("decide_by"))
	})
	if len(bookings) == 0 && len(decisions) == 0 {
		return nil, nil
	}
	zone := book.String("timezone")
	loc, err := time.LoadLocation(zone)
	if zone == "" || err != nil {
		return nil, diagnostic.At("web", "read reminder timezone", fs.ErrInvalid)
	}
	// Count date labels, independent of gaps and folds in local wall time.
	y, m, d := v.Now.In(loc).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	first, last := today.Format(time.DateOnly), today.AddDate(0, 0, 3).Format(time.DateOnly)
	if end := book.String("end_date"); end != "" && end < first {
		return nil, nil
	}
	var rows []core.Data
	for _, item := range decisions {
		if date := item.Data.String("decide_by"); date <= last && item.Data.String("date") >= first {
			rows = append(rows, alert(v, "decision_due", "item", item.ID, item.Data["title"], date, nil))
		}
	}
	for _, booking := range bookings {
		data := booking.Data
		assignee := data.String("assignee_member_id")
		switch data.String("status") {
		case "booked":
			if date := data.String("free_cancel_until"); date >= first && date <= last {
				row := alert(v, "free_cancel_due", "booking", booking.ID, data["title"], date, nil)
				rows = recipients.assign(rows, assignee, row)
			}
		case "todo":
			if sale := saleAlert(v, data.String("item_id"), loc, first, last); sale != nil {
				rows = recipients.assign(rows, assignee, sale)
			}
			if date := data.String("due_date"); fields.Date(date) && date <= last {
				row := alert(v, "booking_due", "booking", booking.ID, data["title"], date, nil)
				row["overdue"] = date < first
				rows = recipients.assign(rows, assignee, row)
			}
		}
	}
	return rows, nil
}

// The ticket site defines the opening instant. The book defines the date.
// The advance and regular windows are more than three days apart.
func saleAlert(v *changes.View, id string, loc *time.Location, first, last string) core.Data {
	item, ok := v.Get("item", id)
	if !ok || item.Data.String("type") != "transport" {
		return nil
	}
	key := core.Object(item.Data["transport"]).String("booking_rule")
	for _, opening := range rules.SaleOpenings(key, item.Data.String("date")) {
		date := opening.In(loc).Format(time.DateOnly)
		if date >= first && date <= last {
			return alert(v, "sale_opens", "item", item.ID, item.Data["title"], date, nil)
		}
	}
	return nil
}
