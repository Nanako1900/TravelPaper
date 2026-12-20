// Package days combines sparse day edits with live items and overnight stays.
package days

import (
	"io/fs"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/history"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

// Register installs day edits and the representation used for conflicts.
func Register(e *changes.Engine) {
	e.Register("patchDay", changes.Policy{}, patch)
	e.Guard("day", guard)
	e.Project("day", func(v *changes.View, r core.Record) core.Data {
		return summary(v, r.ID, v.List("item"), history.Drift(v, r.ID))
	})
}

// List includes days on which nobody has saved any content.
func List(v *changes.View) ([]core.Data, error) {
	b := v.Book().Data
	first, err1 := time.Parse(time.DateOnly, b.String("start_date"))
	last, err2 := time.Parse(time.DateOnly, b.String("end_date"))
	if err1 != nil || err2 != nil || first.After(last) || last.After(first.AddDate(0, 0, 365)) {
		return nil, diagnostic.At("days", "read calendar span", fs.ErrInvalid)
	}
	items := v.List("item")
	drift := history.Drifts(v)
	var rows []core.Data
	for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
		date := day.Format(time.DateOnly)
		rows = append(rows, summary(v, date, items, drift[date]))
	}
	return rows, nil
}

// Summary reads the metadata and derived fields for one local date.
func Summary(v *changes.View, date string) (core.Data, error) {
	if !schedule.InBook(v, date) {
		return nil, &core.Error{Code: core.NotFound}
	}
	return summary(v, date, v.List("item"), history.Drift(v, date)), nil
}

func summary(v *changes.View, date string, items []core.Record, drift int) core.Data {
	day, edited := v.Get("day", date)
	var by, stayID, stayTitle any
	if edited {
		by = day.By
	}
	if stay, found := schedule.Night(items, date); found {
		stayID, stayTitle = stay.ID, stay.Data["title"]
	}
	count := 0
	for _, item := range items {
		if item.Data.String("date") == date {
			count++
		}
	}
	data := core.Data{
		"date": date, "version": int(day.Version), "updated_by_member_id": by,
		"city": day.Data["city"], "title": day.Data["title"], "photo_id": day.Data["photo_id"],
		"stay_item_id": stayID, "stay_title": stayTitle, "drift": drift, "item_count": count,
	}
	attachments.Include(v, "day", date, data)
	return data
}

func validFields(d core.Data) bool {
	return len(d) > 0 && fields.Only(d, "title", "city", "photo_id")
}

func validate(v *changes.View, date string, d core.Data) error {
	if d["title"] != nil && !fields.Text(d["title"], 80) {
		return core.Invalid("title")
	}
	if d["city"] != nil && !fields.String(d["city"], 40) {
		return core.Invalid("city")
	}
	if d["photo_id"] != nil {
		id := d.String("photo_id")
		if !core.ValidID(id) {
			return core.Invalid("photo_id")
		}
		return attachments.CheckPrimary(v, "day", date, id, "")
	}
	return nil
}

func patch(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	if !schedule.InBook(ed.View, c.Target) {
		return changes.Result{}, &core.Error{Code: core.NotFound}
	}
	day, exists := ed.Get("day", c.Target)
	if c.Version == nil {
		return changes.Result{}, core.Invalid("If-Match")
	}
	if *c.Version != day.Version {
		v := ed.Committed()
		return changes.Result{}, &core.Error{Code: core.VersionConflict, Current: summary(v, c.Target, v.List("item"), history.Drift(v, c.Target))}
	}
	if !validFields(c.Input) {
		return changes.Result{}, core.Invalid("body")
	}
	data := fields.Merge(core.Data{"title": nil, "city": nil, "photo_id": nil}, day.Data)
	data = fields.Merge(data, c.Input)
	if err := validate(ed.View, c.Target, data); err != nil {
		return changes.Result{}, err
	}
	var err error
	if exists {
		day, err = ed.Update(day, c.Version, data)
	} else {
		day, err = ed.Create("day", c.Target, data, "")
	}
	if err != nil {
		return changes.Result{}, diagnostic.At("days", "save metadata", err)
	}
	return changes.Result{Body: ed.Render(day)}, nil
}

func guard(v *changes.View, _ *core.Record, r core.Record) error {
	if r.DeletedAt != nil || r.PrivateTo != "" || !schedule.InBook(v, r.ID) ||
		!validFields(r.Data) || validate(v, r.ID, r.Data) != nil {
		return &core.Error{Code: core.NotFound}
	}
	return nil
}
