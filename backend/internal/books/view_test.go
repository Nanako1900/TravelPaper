package books

import (
	"bytes"
	"encoding/json"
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

func libraryEntry(t *testing.T, f *testkit.Fixture) core.Data {
	t.Helper()
	var entry core.Data
	if err := f.Engine.Books(t.Context(), f.Actor, false, func(v *changes.View) error {
		if v.BookID != f.BookID || entry != nil {
			t.Fatalf("unexpected book in library: %s", v.BookID)
		}
		if v.Book().DeletedAt != nil {
			overview, err := Overview(v)
			if e, ok := errors.AsType[*core.Error](err); !ok || e.Code != core.NotFound || overview != nil {
				t.Fatalf("deleted book exposed through overview: %+v, %v", overview, err)
			}
		}
		var err error
		entry, err = Entry(v)
		return err
	}); err != nil || entry == nil {
		t.Fatalf("expected one library entry: %+v, %v", entry, err)
	}
	return entry
}

func TestOverviewAndLibraryHideOtherBooksEvenWithForgedMemberID(t *testing.T) {
	f := fixture()
	other := fixture().Actor
	other.MemberID = f.Actor.MemberID
	reached := func(*changes.View) error {
		t.Fatal("another book's member reached book data")
		return nil
	}
	err := f.Engine.Read(t.Context(), other, f.BookID, reached)
	if problem, ok := errors.AsType[*core.Error](err); !ok || problem.Code != core.NotFound {
		t.Fatalf("unexpected cross-book result: %v", err)
	}
	if err = f.Engine.Books(t.Context(), other, false, reached); err != nil {
		t.Fatal(err)
	}
}

func TestLibraryAndOverviewAllowlistMembersInJoinOrder(t *testing.T) {
	f := fixture()
	other := second(f)
	f.Seed("member", "", core.Data{"status": "left", "order": 4})
	f.Seed("member", "", core.Data{"status": "removed", "order": 5})
	child := f.Seed("member", "", core.Data{
		"name": "团团", "_user_id": nil, "status": "active", "order": 3, "color": 2,
		"avatar_url": nil, "pending_removal": nil,
	})
	b := book(f)
	b.Data["user_id"] = f.Actor.UserID
	b.Data["_user_id"] = f.Actor.UserID
	b.Data["pending_deletion"] = core.Data{
		"requested_by_member_id": other.Actor.MemberID, "requested_at": b.CreatedAt, "account": other.Actor.UserID,
	}
	entry := libraryEntry(t, f)
	cards := core.Clone([]core.Data{
		{"id": f.Actor.MemberID, "name": "阿树", "claimed": true, "avatar_url": nil, "color": 0},
		{"id": other.Actor.MemberID, "name": "小禾", "claimed": true, "avatar_url": nil, "color": 1},
		{"id": child.ID, "name": "团团", "claimed": false, "avatar_url": nil, "color": 2},
	})
	if len(entry) != 20 || entry["deleted_at"] != nil || !reflect.DeepEqual(entry["members"], cards) {
		t.Fatalf("unexpected library projection: %+v", entry)
	}
	delete(entry, "members")
	delete(entry, "deleted_at")
	if err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		overview, err := Overview(v)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(overview["book"], entry) || !reflect.DeepEqual(v.Render(v.Book()), entry) {
			t.Fatal("book, conflict and library disagree")
		}
		people, ok := overview["members"].([]core.Data)
		if !ok || len(people) != len(cards) {
			t.Fatalf("unexpected member count: %+v", people)
		}
		for i, m := range people {
			if m["id"] != cards[i]["id"] || m["status"] != "active" || m["claimed"] != cards[i]["claimed"] || len(m) != 13 {
				t.Fatalf("unexpected full member: %+v", m)
			}
		}
		body, err := json.Marshal(overview)
		if err != nil || bytes.Contains(body, []byte(f.Actor.UserID)) || bytes.Contains(body, []byte(other.Actor.UserID)) {
			t.Fatal("account leaked into book or member projection")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	reject(t, f, f.Request(), command(f, "archiveBook", 2), &core.Error{Code: core.VersionConflict, Current: entry})
}

func TestPhaseUsesDestinationMidnightAndOverviewDerivesOrderedBlankDays(t *testing.T) {
	f := fixture()
	err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		for _, tc := range []struct{ utc, want string }{
			{"2026-12-27T14:59:59Z", "before"}, {"2026-12-27T15:00:00Z", "during"},
			{"2027-01-01T14:59:59Z", "during"}, {"2027-01-01T15:00:00Z", "after"},
		} {
			at, parseErr := time.Parse(time.RFC3339, tc.utc)
			if parseErr != nil {
				t.Fatal(parseErr)
			}
			v.Now = at
			if got := v.Render(v.Book())["phase"]; got != tc.want {
				t.Fatalf("at %s got %v, want %s", tc.utc, got, tc.want)
			}
		}
		out, err := Overview(v)
		days, ok := out["days"].([]core.Data)
		if err != nil || !ok || len(days) != 5 || len(v.List("day")) != 0 ||
			!reflect.DeepEqual(out["counts"], core.Data{"inbox": 0, "bookings_todo": 0, "bookings_total": 0}) {
			t.Fatalf("unexpected overview: %+v, %v", out, err)
		}
		for i, date := range []string{"2026-12-28", "2026-12-29", "2026-12-30", "2026-12-31", "2027-01-01"} {
			want := core.Data{"date": date, "version": 0, "updated_by_member_id": nil, "city": nil, "title": nil,
				"photo_id": nil, "stay_item_id": nil, "drift": 0, "stay_title": nil, "item_count": 0}
			if !reflect.DeepEqual(days[i], want) {
				t.Fatalf("day %d = %+v", i, days[i])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCorruptCalendarFailsClosedWithSafeDiagnostic(t *testing.T) {
	f := fixture()
	book(f).Data["timezone"] = "雾川"
	for _, read := range []func(*changes.View) (core.Data, error){Entry, Overview} {
		err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
			data, readErr := read(v)
			if data != nil {
				t.Fatalf("returned an invalid book: %+v", data)
			}
			return readErr
		})
		if !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("unexpected read error: %v", err)
		}
		var logs bytes.Buffer
		diagnostic.Failure(diagnostic.New(&logs, slog.LevelInfo, "", ""), "handle request", err)
		var line struct {
			Modules, Steps []string
			Reason         string
		}
		if decodeErr := json.Unmarshal(logs.Bytes(), &line); decodeErr != nil ||
			!reflect.DeepEqual(line.Modules, []string{"changes", "books"}) ||
			!reflect.DeepEqual(line.Steps, []string{"read book", "read book settings"}) || line.Reason != "invalid argument" {
			t.Fatalf("missing failure context: %s", logs.String())
		}
		for _, value := range []string{f.Actor.UserID, f.BookID, "雾川", "示例之旅"} {
			if strings.Contains(logs.String(), value) {
				t.Fatal("diagnostics leaked book content or identity")
			}
		}
		t.Log(logs.String())
	}
	before := f.Image
	if _, err := f.Engine.Execute(t.Context(), f.Request(), command(f, "archiveBook", 1)); !errors.Is(err, fs.ErrInvalid) || f.Image != before {
		t.Fatalf("attempted to archive an invalid book: %v", err)
	}
}

func TestDeletedLibraryCardIncludesOnlyLastDepartingMemberAndActiveNames(t *testing.T) {
	f := fixture()
	f.Seed("member", "", core.Data{"status": "left", "order": 2, "_user_id": core.NewID()})
	f.Seed("member", "", core.Data{"name": "团团", "status": "active", "order": 3, "color": 2})
	f.Image.Records[core.Key{Kind: "member", ID: f.Actor.MemberID}].Data["status"] = "left"
	b := book(f)
	now := time.Now().UTC()
	b.DeletedAt = &now
	b.Data["_recover_member_id"] = f.Actor.MemberID
	f.Image.Records[b.Key] = b
	entry := libraryEntry(t, f)
	cards, ok := entry["members"].([]core.Data)
	if !ok || len(cards) != 2 || cards[0].String("id") != f.Actor.MemberID || !cards[0].Bool("claimed") || cards[1].String("name") != "团团" || entry["deleted_at"] == nil || entry["_recover_member_id"] != nil {
		t.Fatalf("wrong recovery card: %+v", entry)
	}
}
