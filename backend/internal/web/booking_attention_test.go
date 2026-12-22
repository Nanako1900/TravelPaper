package web

import (
	"bytes"
	"errors"
	"io/fs"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

func TestBookingAttentionUsesLocalDatesAndAssignee(t *testing.T) {
	f := testkit.New()
	f.Now = time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
	b := f.Seed("book", f.BookID, core.Data{"timezone": "Asia/Tokyo", "end_date": "2027-01-05"})
	add := func(status, due, cancel string, id any) string {
		return f.Seed("booking", "", core.Data{"title": "星原", "status": status, "due_date": due, "free_cancel_until": cancel, "assignee_member_id": id}).ID
	}
	today, last := "2026-12-31", "2027-01-03"
	mine := add("todo", today, "", f.Actor.MemberID)
	open := add("booked", "", last, nil)
	past := add("todo", "2026-12-30", "", nil)
	third := add("todo", last, "", f.Actor.MemberID)
	cancel := add("booked", "", today, f.Actor.MemberID)
	add("todo", "2027-01-04", "", nil)
	add("booked", "", "2027-01-04", nil)
	add("booked", "", "2026-12-30", nil)
	add("booked", today, "", nil)
	add("todo", "", last, nil)
	other := f.Seed("member", "", core.Data{"status": "active", "_user_id": core.NewID()})
	add("todo", today, "", other.ID)
	add("dropped", today, today, nil)
	v := &changes.View{BookID: f.BookID}
	due := alert(v, "booking_due", "booking", mine, "星原", today, nil)
	due["overdue"] = false
	free := alert(v, "free_cancel_due", "booking", open, "星原", last, nil)
	free["assignee_member_id"] = nil
	late := alert(v, "booking_due", "booking", past, "星原", "2026-12-30", nil)
	late["overdue"], late["assignee_member_id"] = true, nil
	lastDue := alert(v, "booking_due", "booking", third, "星原", last, nil)
	lastDue["overdue"] = false
	checkAttention(t, f, f.Actor, due, free, late, lastDue, alert(v, "free_cancel_due", "booking", cancel, "星原", today, nil))
	b.Data["archived"] = true
	f.Image.Records[b.Key] = b
	checkAttention(t, f, f.Actor)
}

func TestBookingAttentionCountsCalendarDaysAcrossClockChanges(t *testing.T) {
	for _, tc := range []struct {
		name, zone    string
		now           time.Time
		third, fourth string
	}{
		// Three days later the local 00:30 does not exist.
		{"skipped midnight", "America/Santiago", time.Date(2026, 9, 3, 4, 30, 0, 0, time.UTC), "2026-09-06", "2026-09-07"},
		// Seventy-two elapsed hours would reach the fourth or only the second day.
		{"short day", "America/New_York", time.Date(2026, 3, 7, 4, 30, 0, 0, time.UTC), "2026-03-09", "2026-03-10"},
		{"long day", "America/New_York", time.Date(2026, 10, 30, 4, 30, 0, 0, time.UTC), "2026-11-02", "2026-11-03"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := testkit.New()
			f.Now = tc.now
			f.Seed("book", f.BookID, core.Data{"timezone": tc.zone, "end_date": tc.fourth})
			add := func(date string) string {
				return f.Seed("booking", "", core.Data{"title": "星原", "status": "booked",
					"free_cancel_until": date, "assignee_member_id": f.Actor.MemberID}).ID
			}
			id := add(tc.third)
			add(tc.fourth)
			checkAttention(t, f, f.Actor, alert(&changes.View{BookID: f.BookID}, "free_cancel_due", "booking", id, "星原", tc.third, nil))
		})
	}
}

func TestInvalidReminderZoneLogsWebStepWithoutBookingTitle(t *testing.T) {
	f := testkit.New()
	f.Seed("book", f.BookID, core.Data{"timezone": "雾川"})
	f.Seed("booking", "", core.Data{"status": "todo", "title": "星原"})
	err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error { _, cause := attentionFor(v); return cause })
	var buf bytes.Buffer
	diagnostic.Failure(diagnostic.New(&buf, slog.LevelInfo, "", ""), "handle request", err)
	s := buf.String()
	if !errors.Is(err, fs.ErrInvalid) || !strings.Contains(s, `"modules":["changes","web"]`) || !strings.Contains(s, "read reminder timezone") || !strings.Contains(s, "invalid argument") || strings.Contains(s, "雾川") || strings.Contains(s, "星原") {
		t.Error(s)
	}
	t.Log(s)
}
