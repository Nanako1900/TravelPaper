package web

import (
	"reflect"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestInboxAttentionOnlyForMyUnfiledFilesOfActiveBooks(t *testing.T) {
	f := testkit.New()
	attachments.Register(f.Engine)
	book := f.Seed("book", f.BookID, core.Data{"timezone": "UTC"})
	add := func(user, role string, deleted bool) string {
		r := f.Seed("attachment", "", core.Data{"filename": "星原.pdf", "role": role})
		r.PrivateTo = user
		if deleted {
			r.DeletedAt = &r.CreatedAt
		}
		f.Image.Records[r.Key] = r
		return r.ID
	}
	older := core.Key{Kind: "attachment", ID: add(f.Actor.UserID, "inbox", false)}
	row := f.Image.Records[older]
	row.CreatedAt = row.CreatedAt.Add(-time.Hour)
	f.Image.Records[older] = row
	id := add(f.Actor.UserID, "inbox", false)
	add(core.NewID(), "inbox", false)
	add(f.Actor.UserID, "receipt", false)
	add(f.Actor.UserID, "inbox", true)
	for _, archived := range []bool{false, true} {
		book.Data["archived"] = archived
		f.Image.Records[book.Key] = book
		if err := f.Engine.ReadHistory(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
			rows, err := attentionFor(v)
			want := []core.Data{alert(v, "inbox_pending", "attachment", id, nil, nil, nil)}
			want[0]["count"] = 2
			if archived {
				want = nil
			}
			if err != nil || len(rows) != len(want) || len(want) != 0 && !reflect.DeepEqual(rows, want) {
				t.Fatalf("archived %v: %v %v", archived, rows, err)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSaleAttentionConvertsTicketSiteOpeningsToBookCalendar(t *testing.T) {
	f := testkit.New()
	book := f.Seed("book", f.BookID, core.Data{"timezone": "UTC", "end_date": "2028-01-02"})
	me := f.Actor.MemberID
	other := f.Seed("member", "", core.Data{"status": "active", "_user_id": core.NewID()})
	add := func(kind, key, date, status string, assignee any, removed bool) string {
		item := f.Seed("item", "", core.Data{"title": "雾川", "type": kind, "transport": core.Data{"booking_rule": key}, "date": date})
		if removed {
			item.DeletedAt = &item.CreatedAt
			f.Image.Records[item.Key] = item
		}
		f.Seed("booking", "", core.Data{"item_id": item.ID, "title": "星原", "status": status, "assignee_member_id": assignee})
		return item.ID
	}
	// The site is already on Jan 1. The book still includes Dec 31,
	// and the Jan 2 smartEX advance opening is Jan 1 at 20:30 UTC.
	f.Now = time.Date(2026, 12, 31, 15, 0, 0, 0, time.UTC)
	today := add("transport", "jp.ekinet", "2027-01-31", "todo", me, false)
	tomorrow := add("transport", "jp.ekinet", "2027-02-01", "todo", me, false)
	last := add("transport", "jp.ekinet", "2027-02-10", "todo", me, false)
	year := add("transport", "jp.smartex", "2028-01-02", "todo", me, false)
	open := add("transport", "jp.ekinet", "2027-02-01", "todo", nil, false)
	add("transport", "jp.ekinet", "2027-01-30", "todo", me, false)
	add("transport", "jp.ekinet", "2027-02-11", "todo", me, false)
	add("transport", "jp.ekinet", "2027-02-05", "todo", me, false)
	add("transport", "jp.ekinet", "2027-02-01", "todo", other.ID, false)
	add("transport", "jp.ekinet", "2027-02-01", "booked", me, false)
	add("transport", "jp.ekinet", "2027-02-01", "dropped", me, false)
	add("transport", "jp.ekinet", "2027-02-01", "todo", me, true)
	add("transport", "unknown", "2027-02-01", "todo", me, false)
	add("other", "jp.ekinet", "2027-02-01", "todo", me, false)
	sale := func(id, date string) core.Data {
		return alert(&changes.View{BookID: f.BookID}, "sale_opens", "item", id, "雾川", date, nil)
	}
	unassigned := sale(open, "2027-01-01")
	unassigned["assignee_member_id"] = nil
	checkAttention(t, f, f.Actor, sale(today, "2026-12-31"), sale(tomorrow, "2027-01-01"),
		sale(last, "2027-01-03"), sale(year, "2027-01-01"), unassigned)
	book.Data["archived"] = true
	f.Image.Records[book.Key] = book
	checkAttention(t, f, f.Actor)
}
