package history_test

import (
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/history"
)

func TestPrivateRestoreCannotConsumeSharedDailySave(t *testing.T) {
	f := setup()
	source := f.save(t)
	f.run(t, f.Request(), personal(120))
	f.Now = f.Now.Add(24 * time.Hour)
	restore := changes.Command{Name: "restoreSnapshot", Target: source, Input: core.Data{"scopes": []any{"ledger"}}}
	checkRestore(t, f.run(t, f.Request(), restore), 1)
	pre := f.Delta.AddSnapshots[0]
	if pre.Kind != "auto_restore" {
		t.Fatal("expected the owner's private pre-restore snapshot")
	}
	f.run(t, f.peer, changes.Command{Name: "patchDay", Target: first, Version: number(0), Input: core.Data{"city": "雾川"}})
	f.read(t, f.peer.Actor, func(v *changes.View) {
		report, err := history.Compare(v, pre.ID, "", false)
		expectMissing(t, report, err)
		page, err := history.List(v, "", 1)
		items := array(t, page, "items")
		if err != nil || len(items) != 1 || items[0]["kind"] != "auto_daily" || items[0]["created_by_member_id"] != nil || items[0]["diff_to_now"] != 1 {
			t.Fatal("first shared edit after another member's private restore was not protected")
		}
	})
}
