package changes_test

import (
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestRecentHistoryExpiresExactlySevenDaysAfterEachEvent(t *testing.T) {
	f, _ := aiFixture()
	fixtureVersions(f)
	peer := core.Actor{UserID: core.NewID(), Via: core.Web}
	f.Seed("member", "", core.Data{"status": "active", "_user_id": peer.UserID, "name": "小禾"})
	row, edit := moving(f)
	start := f.Now
	manual := success(t, f, f.Request(), changes.Command{Name: "createSnapshot", Input: core.Data{"name": "雾川"}})
	source := core.Object(manual.Body).String("id")
	final := success(t, f, f.Request(), changes.Command{Name: "setFinalSnapshot", Target: source})
	finalID := core.Object(final.Body).String("id")
	f.Now = f.Now.Add(time.Hour)
	success(t, f, f.Request(), edit)
	restore := success(t, f, f.Request(), changes.Command{Name: "restoreSnapshot", Target: source, Input: core.Data{"id": row.ID}})
	if restore.GroupID == "" {
		t.Fatal("missing restore")
	}
	check := func(elapsed time.Duration, wantFinal, wantGroup string) {
		t.Helper()
		f.Now = start.Add(elapsed)
		err := f.Engine.ReadHistory(t.Context(), peer, f.BookID, func(v *changes.View) error {
			s, g, member := v.RecentHistory()
			if s.ID != wantFinal || g != wantGroup || wantGroup != "" && member != f.Actor.MemberID || wantGroup == "" && member != "" {
				t.Fatalf("unexpected history reminders after %s", elapsed)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	const week = 7 * 24 * time.Hour
	check(week-time.Microsecond, finalID, restore.GroupID)
	check(week, "", restore.GroupID)
	check(week+time.Hour, "", "")
}
