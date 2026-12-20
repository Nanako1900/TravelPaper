package web

import (
	"cmp"
	"net/http"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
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
	var rows []core.Data
	err = a.Engine.Books(r.Context(), p.Actor, true, func(v *changes.View) error {
		b := v.Book()
		if b.DeletedAt != nil {
			return nil
		}
		rows = append(rows, attentionFor(v)...)
		return nil
	})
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

func attentionFor(v *changes.View) []core.Data {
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
	return rows
}
