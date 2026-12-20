// Package testkit provides a transaction fake for domain tests. Production
// entry points must use the PostgreSQL implementation.
package testkit

import (
	"context"
	"errors"
	"maps"
	"sync"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Fixture starts with one book and one active, claimed member.
type Fixture struct {
	Engine  *changes.Engine
	BookID  string
	Actor   core.Actor
	Image   *state.Image
	Failure error
	Last    state.Scope
	Delta   *state.Delta
	Now     time.Time
	mu      sync.Mutex
	memos   map[[2][32]byte]*state.Memo
}

// New builds an isolated book. Register handlers on Engine before use.
func New() *Fixture {
	f := &Fixture{BookID: core.NewID(), Actor: core.Actor{UserID: core.NewID(), MemberID: core.NewID(), Via: core.Web}, Image: state.NewImage(), memos: make(map[[2][32]byte]*state.Memo)}
	f.Engine = changes.NewWithRepository(f)
	f.Seed("book", f.BookID, core.Data{"title": "示例之旅", "archived": false})
	f.Seed("member", f.Actor.MemberID, core.Data{"name": "阿树", "status": "active", "order": 1, "color": 0, "avatar_url": nil, "_user_id": f.Actor.UserID, "pending_removal": nil})
	return f
}

// Request uses the original account, with no client-specified group.
func (f *Fixture) Request() changes.Request { return changes.Request{Actor: f.Actor, BookID: f.BookID} }

// Seed adds an initial row without fabricating any operations.
func (f *Fixture) Seed(kind, id string, d core.Data) core.Record {
	if id == "" {
		id = core.NewID()
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	r := core.Record{Key: core.Key{Kind: kind, ID: id}, BookID: f.BookID, Data: core.Clone(d), Version: 1, By: f.Actor.MemberID, CreatedAt: now, UpdatedAt: now}
	f.Image.Records[r.Key] = r
	return r
}

// Run provides the callback with a copy and commits only a successful delta.
func (f *Fixture) Run(ctx context.Context, scope state.Scope, fn func(*state.Image) (*state.Delta, error)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.Now.IsZero() {
		scope.Now = f.Now
	} else if scope.Clock != nil {
		scope.Now = scope.Clock()
	}
	f.Last = scope
	img := state.NewImage()
	img.AsOf = scope.Now
	for k, v := range f.Image.Records {
		img.Records[k] = core.Clone(v)
	}
	img.Groups = core.Clone(f.Image.Groups)
	for id, snap := range f.Image.Snapshots {
		copied := *snap
		copied.Records = maps.Clone(snap.Records)
		img.Snapshots[id] = &copied
	}
	img.Trash = maps.Clone(f.Image.Trash)
	img.Avatars = core.Clone(f.Image.Avatars)
	img.Reversed = maps.Clone(f.Image.Reversed)
	var key [2][32]byte
	if scope.Replay != nil {
		key = [2][32]byte{scope.Replay.Actor, scope.Replay.Key}
		img.Replay = f.memos[key]
	}
	d, err := fn(img)
	if err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if f.Failure != nil {
		return f.Failure
	}
	if d == nil {
		return nil
	}
	if !scope.Write {
		return errors.New("write in read callback")
	}
	f.Delta = d
	img.Replay = nil
	f.Image = img
	if d.Memo != nil {
		f.memos[key] = d.Memo
	}
	return nil
}

// BookIDs also lists recoverable books for the last departing account.
func (f *Fixture) BookIDs(_ context.Context, user string) ([]string, error) {
	var books []string
	for _, r := range f.Image.Records {
		if r.Kind != "member" || r.DeletedAt != nil || r.Data.String("_user_id") != user {
			continue
		}
		book := f.Image.Records[core.Key{Kind: "book", ID: r.BookID}]
		status := r.Data.String("status")
		if status == "active" || status == "left" && book.DeletedAt != nil && book.By == r.ID && book.Data.String("_recover_member_id") == r.ID {
			books = append(books, r.BookID)
		}
	}
	return books, f.Failure
}

// InviteBook resolves an enabled test invitation.
func (f *Fixture) InviteBook(_ context.Context, digest string) (string, error) {
	for _, r := range f.Image.Records {
		if r.Kind == "invite" && r.DeletedAt == nil && r.Data.Bool("enabled") && r.Data.String("_digest") == digest {
			return r.BookID, f.Failure
		}
	}
	return "", &core.Error{Code: core.NotFound}
}

// ShareBook resolves only the current enabled share of a live book.
func (f *Fixture) ShareBook(_ context.Context, digest string) (state.ShareLink, error) {
	if f.Failure != nil {
		return state.ShareLink{}, f.Failure
	}
	for _, r := range f.Image.Records {
		b, ok := f.Image.Records[core.Key{Kind: "book", ID: r.BookID}]
		if r.Kind == "share" && r.DeletedAt == nil && r.Data.Bool("enabled") && r.Data.String("_digest") == digest && ok && b.DeletedAt == nil {
			now := f.Now
			if now.IsZero() {
				now = time.Now()
			}
			return state.ShareLink{BookID: r.BookID, Grant: core.Clone(r.Data), AsOf: now}, nil
		}
	}
	return state.ShareLink{}, &core.Error{Code: core.NotFound}
}

// Purge has no clock-driven fake. Exercise expiry using PostgreSQL.
func (f *Fixture) Purge(context.Context, time.Time) (int64, error) {
	return 0, errors.New("purge requires integration test")
}

// Openings returns pending group IDs only when no live book exists.
func (f *Fixture) Openings(_ context.Context, user string) (map[string]string, error) {
	out := map[string]string{}
	for _, g := range f.Image.Groups {
		if g.UserID == user && g.Status == "held" && len(g.Pending) > 0 && g.Pending[0].After.Kind == "book" {
			if _, exists := f.Image.Records[core.Key{Kind: "book", ID: g.BookID}]; !exists {
				out[g.ID] = g.BookID
			}
		}
	}
	return out, f.Failure
}
