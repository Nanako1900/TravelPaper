package book

import (
	"reflect"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

// DayJournal reads one local date, including dates without an itinerary.
func DayJournal(v *changes.View, date string) (core.Data, error) {
	if !schedule.InBook(v, date) {
		return nil, &core.Error{Code: core.NotFound}
	}
	return core.Data{"date": date, "entries": Journals(v, date)}, nil
}

// Journals follows the order of joining, including departed authors.
func Journals(v *changes.View, date string) []core.Data {
	entries := make(map[string]core.Record)
	for _, r := range v.List("journal") {
		if r.Data["date"] == date {
			entries[r.Data.String("member_id")] = r
		}
	}
	out := make([]core.Data, 0, len(entries))
	for _, m := range members.Ordered(v, false) {
		if r, ok := entries[m.ID]; ok {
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
	// REST clears an entry with null or "". The MCP tool stores "" as text.
	put := c.Name == "putJournal"
	body, present := c.Input["body_md"]
	remove := put && (body == nil || body == "")
	if !present || len(c.Input) != 1 || !remove && !markdown(body) {
		return changes.Result{}, core.Invalid("body_md")
	}
	d := core.Data{"member_id": ed.Actor.MemberID, "date": c.Target, "body_md": body}
	old, exists := mine(ed.View, c.Target)
	var row core.Record
	var err error
	status := 200
	switch {
	case exists && !ed.OwnsJournal(old.ID):
		return changes.Result{}, &core.Error{Code: core.Forbidden}
	case !exists && c.Version != nil && *c.Version != 0:
		return changes.Result{}, &core.Error{Code: core.NotFound}
	case exists && put && c.Version == nil:
		return changes.Result{}, ed.Conflict(old)
	case remove:
		if exists {
			err = ed.Delete(old, c.Version)
		}
	case exists:
		row, err = ed.Update(old, c.Version, d)
	default:
		status = 201
		row, err = ed.CreateJournal(d)
	}
	if err != nil {
		return changes.Result{}, err
	}
	if put {
		day, readErr := DayJournal(ed.View, c.Target)
		return changes.Result{Body: day}, readErr
	}
	return changes.Result{Status: status, Body: ed.Render(row)}, nil
}

func guardJournal(v *changes.View, before *core.Record, after core.Record) error {
	forbidden := &core.Error{Code: core.Forbidden}
	d := after.Data
	date := d.String("date")
	if after.PrivateTo != "" || d.String("member_id") != v.Actor.MemberID || !schedule.InBook(v, date) || !fields.Only(d, "member_id", "date", "body_md") || !markdown(d["body_md"]) {
		return forbidden
	}
	if before != nil && (!v.OwnsJournal(before.ID) || before.PrivateTo != "" || before.Data["member_id"] != v.Actor.MemberID || before.Data["date"] != date) {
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
