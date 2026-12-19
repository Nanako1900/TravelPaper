package changes_test

import (
	"slices"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestLiveKeysMatchGetWithoutDisclosingForeignPrivateOrDeletedRows(t *testing.T) {
	f := testkit.New()
	member := f.Seed("expense", "", core.Data{})
	member.PrivateTo = f.Actor.UserID
	peer := f.Seed("expense", "", core.Data{})
	peer.PrivateTo = core.NewID()
	foreign := f.Seed("item", "", core.Data{})
	foreign.BookID = core.NewID()
	removed := f.Seed("item", "", core.Data{})
	removed.DeletedAt = new(time.Now())
	for _, r := range []core.Record{member, peer, foreign, removed} {
		f.Image.Records[r.Key] = r
	}
	err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		keys := v.LiveKeys()
		if len(keys) != 3 || !slices.Contains(keys, member.Key) {
			t.Fatal("wrong visible keys")
		}
		for k := range f.Image.Records {
			_, ok := v.Get(k.Kind, k.ID)
			if slices.Contains(keys, k) != ok {
				t.Fatal("keys diverge from Get")
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
