package changes_test

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestHeldConflictingChainNeverAdoptsAnotherWritersVersion(t *testing.T) {
	for _, interfere := range []bool{true, false} {
		f := testkit.New()
		a, c := moving(f)
		second := core.Clone(a)
		second.Data["title"] = "星原"
		second.Version++
		independent := f.Seed("item", "", a.Data)
		g := proposal(f, a, second, independent)
		g.Pending[1].After.Data["title"] = "小禾"
		if interfere {
			peer := core.Actor{UserID: core.NewID(), Via: core.Web}
			f.Seed("member", "", core.Data{"status": "active", "_user_id": peer.UserID, "name": "团团"})
			c.Input = core.Data{"title": "团团"}
			success(t, f, changes.Request{Actor: peer, BookID: f.BookID}, c)
		}
		got := success(t, f, f.Request(), changes.Command{Name: "confirmChangeSet", Target: g.ID})
		result := core.Object(got.Body)
		current := f.Image.Records[a.Key]
		if result["status"] != "applied" || f.Image.Records[independent.Key].Data["title"] != "星原" || f.Image.Records[independent.Key].Version != 2 {
			t.Fatal("independent proposal did not apply")
		}
		if !interfere {
			if result["skipped"] != nil || current.Data["title"] != "小禾" || current.Version != 3 || len(f.Delta.Ops) != 3 {
				t.Fatal("valid dependent chain did not apply")
			}
			continue
		}
		if current.Data["title"] != "团团" || current.Version != 2 || len(f.Delta.Ops) != 1 || f.Delta.Ops[0].ID != g.Pending[2].ID {
			t.Fatal("a dependent proposal adopted a concurrent writer's version")
		}
		skipped, ok := result["skipped"].([]core.Data)
		if !ok || len(skipped) != 2 || skipped[0]["op_id"] != g.Pending[0].ID || skipped[1]["op_id"] != g.Pending[1].ID {
			t.Fatalf("skipped = %#v", result["skipped"])
		}
	}
}
