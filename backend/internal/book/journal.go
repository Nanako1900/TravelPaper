package book

import (
	"reflect"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

// Journals returns the day's entries in stable creation order.
func Journals(v *changes.View, date string) []core.Data {
	out := []core.Data{}
	for _, r := range v.List("journal") {
		if r.Data["date"] == date {
			out = append(out, v.Render(r))
		}
	}
	return out
}

func mine(v *changes.View, date string) (core.Record, bool) {
	for _, r := range v.List("journal") {
		if r.Data["member_id"] == v.Actor.MemberID && r.Data["date"] == date {
			return r, true
		}
	}
	return core.Record{}, false
}

func writeJournal(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	if !schedule.InBook(ed.View, c.Target) {
		return changes.Result{}, &core.Error{Code: core.NotFound}
	}
	if len(c.Input) != 1 || !fields.Only(c.Input, "body_md") || !markdown(c.Input["body_md"]) {
		return changes.Result{}, core.Invalid("body_md")
	}
	d := core.Data{"member_id": ed.Actor.MemberID, "date": c.Target, "body_md": c.Input["body_md"]}
	old, exists := mine(ed.View, c.Target)
	if !exists {
		if c.Version != nil && *c.Version != 0 {
			return changes.Result{}, &core.Error{Code: core.NotFound}
		}
		row, err := ed.CreateJournal(d)
		if err != nil {
			return changes.Result{}, err
		}
		return changes.Result{Status: 201, Body: ed.Render(row)}, nil
	}
	row, err := ed.Update(old, c.Version, d)
	if err != nil {
		return changes.Result{}, err
	}
	return changes.Result{Body: ed.Render(row)}, nil
}

func guardJournal(v *changes.View, before *core.Record, after core.Record) error {
	forbidden := &core.Error{Code: core.Forbidden}
	d := after.Data
	date := d.String("date")
	if after.PrivateTo != "" || d.String("member_id") != v.Actor.MemberID || !schedule.InBook(v, date) || !fields.Only(d, "member_id", "date", "body_md") || !markdown(d["body_md"]) {
		return forbidden
	}
	if before != nil && (before.PrivateTo != "" || before.Data["member_id"] != v.Actor.MemberID || before.Data["date"] != date) {
		return forbidden
	}
	if after.DeletedAt != nil && (before == nil || !reflect.DeepEqual(before.Data, d)) {
		return forbidden
	}
	if old, exists := mine(v, date); exists && old.ID != after.ID {
		return core.Rule("already_exists")
	}
	return nil
}
