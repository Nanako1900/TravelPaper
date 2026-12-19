// Package book implements editable narrative content shared by REST and MCP.
// Markdown remains opaque text. Only a reader may render it.
package book

import (
	"cmp"
	"reflect"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

// Register attaches the page and journal commands and their replay guards.
func Register(e *changes.Engine) {
	e.Register("createPage", changes.Policy{}, createPage)
	e.Register("patchPage", changes.Policy{}, patchPage)
	e.Register("writeJournal", changes.Policy{History: true}, writeJournal)
	e.Guard("page", guardPage)
	e.Guard("journal", guardJournal)
}

// ListPages orders pages by the editable key, then ID for tied positions.
func ListPages(v *changes.View) []core.Data {
	pages := v.List("page")
	slices.SortStableFunc(pages, func(a, b core.Record) int { return cmp.Compare(a.Data.String("sort"), b.Data.String("sort")) })
	out := make([]core.Data, len(pages))
	for i, r := range pages {
		out[i] = v.Render(r)
	}
	return out
}

// GetPage returns a live page from this book.
func GetPage(v *changes.View, id string) (core.Data, error) {
	r, ok := v.Get("page", id)
	if !ok {
		return nil, &core.Error{Code: core.NotFound}
	}
	return v.Render(r), nil
}

var pageKeys = []string{"title", "body_md", "sort", "kind", "pinned_date"}

func markdown(v any) bool { return v == "" || fields.String(v, 65536) }

func validatePage(v *changes.View, d core.Data) error {
	if !fields.Text(d["title"], 80) {
		return core.Invalid("title")
	}
	if !markdown(d["body_md"]) {
		return core.Invalid("body_md")
	}
	if !fields.Text(d["sort"], 128) {
		return core.Invalid("sort")
	}
	if d["kind"] != "page" && d["kind"] != "original" {
		return core.Invalid("kind")
	}
	if d["pinned_date"] != nil {
		date := d.String("pinned_date")
		if !fields.Date(date) {
			return core.Invalid("pinned_date")
		}
		if !schedule.InBook(v, date) {
			return core.Rule("date_outside_book")
		}
	}
	return nil
}

func createPage(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	if c.Target != "" || c.Version != nil || !fields.Only(c.Input, pageKeys...) {
		return changes.Result{}, core.Invalid("body")
	}
	data := fields.Merge(core.Data{"kind": "page", "pinned_date": nil, "sort": core.NewID()}, c.Input)
	if err := validatePage(ed.View, data); err != nil {
		return changes.Result{}, err
	}
	row, err := ed.Create("page", "", data, "")
	if err != nil {
		return changes.Result{}, err
	}
	return changes.Result{Status: 201, Body: ed.Render(row)}, nil
}

func patchPage(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	row, err := ed.Check("page", c.Target, c.Version)
	if err != nil {
		return changes.Result{}, err
	}
	if len(c.Input) == 0 || !fields.Only(c.Input, pageKeys...) {
		return changes.Result{}, core.Invalid("body")
	}
	data := fields.Merge(row.Data, c.Input)
	if err = validatePage(ed.View, data); err != nil {
		return changes.Result{}, err
	}
	row, err = ed.Update(row, c.Version, data)
	if err != nil {
		return changes.Result{}, err
	}
	return changes.Result{Body: ed.Render(row)}, nil
}

func guardPage(v *changes.View, before *core.Record, after core.Record) error {
	forbidden := &core.Error{Code: core.Forbidden}
	if after.PrivateTo != "" || before != nil && before.PrivateTo != "" {
		return forbidden
	}
	if after.DeletedAt != nil {
		if before == nil || before.DeletedAt != nil || !reflect.DeepEqual(before.Data, after.Data) {
			return forbidden
		}
		return nil
	}
	delete(after.Data, "_restored_from")
	if len(after.Data) != len(pageKeys) || !fields.Only(after.Data, pageKeys...) || validatePage(v, after.Data) != nil {
		return forbidden
	}
	return nil
}
