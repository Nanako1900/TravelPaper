package changes

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

// Get returns a detached, live record belonging to this book and viewer.
func (v *View) Get(kind, id string) (core.Record, bool) {
	r, ok := v.image.Records[core.Key{Kind: kind, ID: id}]
	if !ok || !v.visible(r) || r.DeletedAt != nil {
		return core.Record{}, false
	}
	return core.Clone(r), true
}

func (v *View) visible(r core.Record) bool {
	return r.BookID == v.BookID && (r.PrivateTo == "" || r.PrivateTo == v.Actor.UserID)
}

// SharedChange limits replay to one public row of this book.
func (v *View) SharedChange(before *core.Record, after core.Record) bool {
	return core.ValidID(after.ID) && after.BookID == v.BookID && after.PrivateTo == "" &&
		(before == nil || before.BookID == v.BookID && before.Key == after.Key && before.PrivateTo == "")
}

// CheckDeletion rejects a tombstone that rewrites data recoverable from trash.
func CheckDeletion(before *core.Record, after core.Record) error {
	if before == nil || before.DeletedAt != nil || after.DeletedAt == nil || !reflect.DeepEqual(before.Data, after.Data) {
		return &core.Error{Code: core.Forbidden}
	}
	return nil
}

// StripRestore validates the optional restore marker on a detached replay
// image before checking its complete set of business fields.
func StripRestore(d core.Data) bool {
	if _, ok := d["_restored_from"]; !ok {
		return true
	}
	if !core.ValidID(d.String("_restored_from")) {
		return false
	}
	delete(d, "_restored_from")
	return true
}

// LiveKeys returns only the keys that Get can read, in unspecified order.
// Compare revisions first to avoid decoding unchanged snapshot data.
func (v *View) LiveKeys() []core.Key {
	out := make([]core.Key, 0, len(v.image.Records))
	for key, r := range v.image.Records {
		if r.DeletedAt == nil && v.visible(r) {
			out = append(out, key)
		}
	}
	return out
}

// List orders by key for deterministic selection. Resources apply their
// own business ordering, such as the order of joining a book.
func (v *View) List(kind string) []core.Record {
	out := []core.Record{}
	for key := range v.image.Records {
		if key.Kind == kind {
			if r, ok := v.Get(kind, key.ID); ok {
				out = append(out, r)
			}
		}
	}
	slices.SortFunc(out, func(a, b core.Record) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// MemberAvatar reads the latest account picture at the same snapshot as the
// book. Only a visible binding can select a profile. New members and departed
// members use the picture recorded when they joined.
func (v *View) MemberAvatar(m core.Record) any {
	if m.Kind != "member" || !v.visible(m) {
		return nil
	}
	if m.Data.String("status") == "active" {
		if picture, ok := v.image.Avatars[m.Data.String("_user_id")]; ok {
			if picture == nil {
				return nil
			}
			return *picture
		}
	}
	return m.Data["avatar_url"]
}

// Render uses the same projection for normal and conflict responses.
func (v *View) Render(r core.Record) core.Data {
	if !v.visible(r) {
		return nil
	}
	if project := v.engine.projections[r.Kind]; project != nil {
		return project(v, core.Clone(r))
	}
	return r.Public()
}

// RenderAll preserves the caller's order and returns an empty JSON array
// for a list with no visible records.
func (v *View) RenderAll(rows []core.Record) []core.Data {
	out := make([]core.Data, 0, len(rows))
	for _, r := range rows {
		if v.visible(r) {
			out = append(out, v.Render(r))
		}
	}
	return out
}

// Reply renders a successful write with the same projection as a conflict.
// A failed write never publishes partial record data.
func (v *View) Reply(status int, row core.Record, err error) (Result, error) {
	if err != nil {
		return Result{}, err
	}
	return Result{Status: status, Body: v.Render(row)}, nil
}

func (e *Engine) timeNow() time.Time { return e.now().UTC().Truncate(time.Microsecond) }

func (e *Engine) view(actor core.Actor, scope state.Scope, policy Policy, img *state.Image) (*View, error) {
	v := &View{Actor: actor, BookID: scope.BookID, Now: img.AsOf, engine: e, image: img}
	book, exists := img.Records[core.Key{Kind: "book", ID: v.BookID}]
	access := core.Access{BookID: v.BookID, Write: scope.Write, HumanOnly: policy.HumanOnly, Archived: book.Data.Bool("archived"), UndoArchive: policy.Unarchive, Deleted: book.DeletedAt != nil, AllowDeleted: policy.AllowDeleted, Create: policy.CreateBook || policy.Join}
	if policy.CreateBook && exists {
		return nil, core.Rule("already_exists")
	}
	if !exists && scope.OpeningID != "" {
		return v.openingView(scope.OpeningID)
	}
	if !policy.CreateBook && (!exists || !v.visible(book) || book.DeletedAt != nil && !v.Now.Before(book.DeletedAt.Add(7*24*time.Hour))) {
		return nil, &core.Error{Code: core.NotFound}
	}
	if policy.Join && access.Deleted {
		return nil, &core.Error{Code: core.NotFound}
	}
	if scope.Recovery && book.By == book.Data.String("_recover_member_id") {
		access.RecoveryMemberID = book.By
	}
	if scope.Withdrawal != nil {
		access.WithdrawalMemberID = v.withdrawalMember(*scope.Withdrawal)
	}
	bound, err := core.Authorize(actor, access, v.List("member"))
	if err != nil {
		return nil, err
	}
	if policy.CreateBook {
		bound.MemberID = core.NewID()
	}
	v.Actor = bound
	return v, nil
}

// Read authorizes before any application callback can see data.
func (e *Engine) Read(ctx context.Context, actor core.Actor, bookID string, fn func(*View) error) error {
	return e.read(ctx, actor, bookID, Policy{}, fn)
}

func (e *Engine) read(ctx context.Context, actor core.Actor, bookID string, policy Policy, fn func(*View) error) error {
	if err := checkRequest(actor, bookID); err != nil {
		return err
	}
	scope := state.Scope{BookID: bookID, UserID: actor.UserID, Clock: e.timeNow,
		ReadPlan: policy.readPlan, History: policy.History, Snapshots: policy.Snapshots, Recovery: policy.AllowDeleted && actor.Via == core.Web}
	err := e.db.Run(ctx, scope, func(img *state.Image) (*state.Delta, error) {
		view, err := e.view(actor, scope, policy, img)
		if err != nil {
			return nil, err
		}
		return nil, fn(view)
	})
	if policy.Snapshots {
		return diagnostic.At("changes", "read snapshots", err)
	}
	return diagnostic.At("changes", "read book", err)
}

func checkRequest(actor core.Actor, bookID string) error {
	if !core.ValidID(actor.UserID) || actor.Via != core.Web && actor.Via != core.MCP {
		return &core.Error{Code: core.Unauthenticated}
	}
	if !core.ValidID(bookID) {
		return &core.Error{Code: core.NotFound}
	}
	return nil
}
