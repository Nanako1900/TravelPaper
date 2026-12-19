package web

import (
	"bytes"
	"errors"
	"io/fs"
	"log/slog"
	"reflect"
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
	b := f.Seed("book", f.BookID, core.Data{"timezone": "Asia/Tokyo"})
	add := func(status, due, cancel string, id any) string {
		return f.Seed("booking", "", core.Data{"title": "星原", "status": status, "due_date": due, "free_cancel_until": cancel, "assignee_member_id": id}).ID
	}
	today, last := "2026-12-31", "2027-01-03"
	mine := add("todo", today, "", f.Actor.MemberID)
	open := add("booked", "", last, nil)
	add("todo", "2026-12-30", "", nil)
	add("todo", "2027-01-04", "", nil)
	add("booked", today, "", nil)
	add("todo", "", last, nil)
	add("todo", today, "", core.NewID())
	add("dropped", today, today, nil)
	verify := func(archived bool) {
		b.Data["archived"] = archived
		f.Image.Records[b.Key] = b
		if err := f.Engine.ReadHistory(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
			v.Now = time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
			rows, err := attentionFor(v)
			if err != nil {
				return err
			}
			if archived {
				if len(rows) != 0 {
					t.Error("archived book")
				}
				return nil
			}
			want := []core.Data{alert(v, "booking_due", "booking", mine, "星原", today, nil), alert(v, "free_cancel_due", "booking", open, "星原", last, nil)}
			if !reflect.DeepEqual(rows, want) {
				t.Fatalf("visible local reminders %v", rows)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	verify(false)
	verify(true)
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
