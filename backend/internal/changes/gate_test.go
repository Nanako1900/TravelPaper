package changes_test

import (
	"context"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

type waitingRepository struct {
	*testkit.Fixture
	at time.Time
}

func (r waitingRepository) Run(ctx context.Context, s state.Scope, fn func(*state.Image) (*state.Delta, error)) error {
	// Simulate acquiring the database lock exactly when recovery expires.
	if s.Clock != nil {
		s.Clock = func() time.Time { return r.at }
	}
	return r.Fixture.Run(ctx, s, fn)
}

func TestWaitingWriterCannotResurrectAtExpiry(t *testing.T) {
	f := testkit.New()
	item, _ := moving(f)
	deleted := time.Now().UTC().Truncate(time.Microsecond)
	item.DeletedAt = &deleted
	f.Image.Records[item.Key] = item
	tombstone := state.Trash{ID: core.NewID(), BookID: f.BookID, Key: item.Key, Version: item.Version, DeletedAt: deleted, ExpiresAt: deleted.Add(30 * 24 * time.Hour)}
	f.Image.Trash[tombstone.ID] = tombstone
	e := changes.NewWithRepository(waitingRepository{f, tombstone.ExpiresAt})
	_, err := e.Execute(t.Context(), f.Request(), changes.Command{Name: "restoreTrashEntry", Target: tombstone.ID})
	_ = expect(t, err, core.NotFound, "")
	book := f.Image.Records[core.Key{Kind: "book", ID: f.BookID}]
	book.DeletedAt = &deleted
	f.Image.Records[book.Key] = book
	e = changes.NewWithRepository(waitingRepository{f, deleted.Add(7 * 24 * time.Hour)})
	e.Register("recover", changes.Policy{AllowDeleted: true}, func(*changes.Editor, changes.Command) (changes.Result, error) {
		t.Fatal("allowed expired book restoration")
		return changes.Result{}, nil
	})
	_, err = e.Execute(t.Context(), f.Request(), changes.Command{Name: "recover"})
	_ = expect(t, err, core.NotFound, "")
}

func TestPrivateGroupIsIndistinguishableFromAbsentOnAppend(t *testing.T) {
	f := testkit.New()
	_, c := moving(f)
	res := success(t, f, f.Request(), c)
	g := f.Image.Groups[res.GroupID]
	g.Ops[0].After.PrivateTo = f.Actor.UserID
	req := f.Request()
	req.Actor.UserID = core.NewID()
	f.Seed("member", "", core.Data{"name": "小禾", "status": "active", "_user_id": req.Actor.UserID})
	for _, id := range []string{res.GroupID, core.NewID()} {
		req.GroupID = id
		_, err := f.Engine.Execute(t.Context(), req, c)
		_ = expect(t, err, core.NotFound, "")
	}
}
