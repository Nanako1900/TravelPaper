package bookexport

import (
	"cmp"
	"io/fs"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/book"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/days"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

type files struct {
	rows []core.Record
	ids  map[string]bool
}

// A reference needs permission at both instants. CanReadHistory alone permits
// tombstones, so a historical file must also be among today's readable files.
func selectFiles(source, live *changes.View, current map[string]bool) files {
	out := files{ids: make(map[string]bool)}
	for _, r := range source.List("attachment") {
		if !core.ValidID(r.ID) || source != live && !current[r.ID] {
			continue
		}
		row, err := attachments.Read(source, r.ID)
		if err != nil {
			continue
		}
		if target := core.Object(row.Data["target"]); target != nil {
			key := core.Key{Kind: target.String("type"), ID: target.String("id")}
			if !live.CanReadHistory(key) || !source.CanReadHistory(key) {
				continue
			}
		}
		out.rows = append(out.rows, row)
		out.ids[r.ID] = true
	}
	return out
}

func (f files) metadata(v *changes.View, historical bool) []core.Data {
	out := make([]core.Data, 0, len(f.rows))
	for _, r := range f.rows {
		var target any
		if t := core.Object(r.Data["target"]); t != nil {
			target = core.Data{"type": t.String("type"), "id": t.String("id")}
		}
		if historical {
			out = append(out, core.Data{"id": r.ID, "role": r.Data.String("role"), "target": target})
		} else {
			d := v.Render(r)
			d["target"] = target
			out = append(out, d)
		}
	}
	return out
}

// Projections compute reverse links inside their own view. Remove references
// to photos and receipts excluded by the second visibility check.
func (f files) filterLinks(d core.Data) {
	for _, field := range []string{"photo_id", "cover_photo_id"} {
		if d[field] != nil && !f.ids[d.String(field)] {
			d[field] = nil
		}
	}
	for _, field := range []string{"photo_ids", "attachment_ids"} {
		if ids, ok := d[field].([]any); ok {
			ids = f.keep(ids)
			if len(ids) == 0 && field == "photo_ids" {
				delete(d, field)
			} else {
				d[field] = ids
			}
		}
	}
	// Candidate photo lists are required, even when all of the saved
	// photos were subsequently deleted or excluded from the archive.
	candidates, _ := d["candidates"].([]any)
	for _, raw := range candidates {
		candidate := core.Object(raw)
		if ids, ok := candidate["photo_ids"].([]any); ok {
			candidate["photo_ids"] = f.keep(ids)
		}
	}
}

func (f files) keep(ids []any) []any {
	return slices.DeleteFunc(ids, func(value any) bool {
		id, _ := value.(string)
		return !f.ids[id]
	})
}

func document(source, live *changes.View, files files) (core.Data, error) {
	d := core.Data{"attachments": files.metadata(source, source != live)}
	// An AI-created book has an automatic snapshot before the book existed.
	d["book"], d["days"] = nil, []core.Data{}
	if b, ok := source.Get("book", source.BookID); ok {
		info := source.Render(b)
		if info == nil {
			return nil, fs.ErrInvalid
		}
		files.filterLinks(info)
		calendar, err := days.List(source)
		if err != nil {
			return nil, err
		}
		for _, day := range calendar {
			files.filterLinks(day)
		}
		d["book"], d["days"] = info, calendar
	}
	for _, kind := range []string{"member", "item", "leg", "booking", "expense", "rate", "transfer", "page", "journal"} {
		rows := ordered(source, kind)
		values := make([]core.Data, 0, len(rows))
		for _, r := range rows {
			if !live.CanReadHistory(r.Key) {
				continue
			}
			data := source.Render(r)
			if data == nil {
				return nil, fs.ErrInvalid
			}
			files.filterLinks(data)
			if id := data.String("expense_id"); id != "" && !live.CanReadHistory(core.Key{Kind: "expense", ID: id}) {
				data["expense_id"] = nil
			}
			values = append(values, data)
		}
		d[kind+"s"] = values
	}
	return d, nil
}

func ordered(v *changes.View, kind string) []core.Record {
	switch kind {
	case "member":
		return members.Ordered(v, false)
	case "page":
		return book.OrderedPages(v)
	}
	rows := v.List(kind)
	switch kind {
	case "journal":
		rank := make(map[string]int)
		for i, m := range members.Ordered(v, false) {
			rank[m.ID] = i
		}
		slices.SortFunc(rows, func(a, b core.Record) int {
			return cmp.Or(cmp.Compare(a.Data.String("date"), b.Data.String("date")),
				cmp.Compare(rank[a.Data.String("member_id")], rank[b.Data.String("member_id")]))
		})
	case "item", "leg":
		slices.SortFunc(rows, func(a, b core.Record) int {
			return cmp.Or(cmp.Compare(a.Data.String("date"), b.Data.String("date")), schedule.Order(a, b))
		})
	}
	return rows
}
