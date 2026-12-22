package changes

import (
	"context"
	"errors"
	"io/fs"
	"slices"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

// Book returns a copy, including the tombstone only in authorized deletion
// recovery and library views. All normal reads reject deleted books.
func (v *View) Book() core.Record {
	return core.Clone(v.image.Records[core.Key{Kind: "book", ID: v.BookID}])
}

// Books rechecks membership and connection scope in each read transaction.
// A concurrent departure between the index and the read simply hides that book.
func (e *Engine) Books(ctx context.Context, actor core.Actor, history bool, visit func(*View) error) error {
	return e.visitBooks(ctx, actor, Policy{History: history, AllowDeleted: true}, visit)
}

func (e *Engine) visitBooks(ctx context.Context, actor core.Actor, policy Policy, visit func(*View) error) error {
	if !core.ValidID(actor.UserID) || actor.Via != core.Web && actor.Via != core.MCP ||
		actor.Via == core.MCP && (actor.Connection == nil || actor.AIConnectionID == "") ||
		actor.Via == core.Web && (actor.Connection != nil || actor.AIConnectionID != "") {
		return &core.Error{Code: core.Unauthenticated}
	}
	ids, err := e.db.BookIDs(ctx, actor.UserID)
	if err != nil {
		return diagnostic.At("changes", "list accessible books", err)
	}
	for _, id := range ids {
		if actor.Via == core.MCP && !slices.Contains(actor.Connection.BookIDs, id) {
			continue
		}
		visited := false
		err = e.read(ctx, actor, id, policy, func(v *View) error { visited = true; return visit(v) })
		if err != nil {
			if problem, ok := errors.AsType[*core.Error](err); !visited && ok && problem.Code == core.NotFound {
				continue
			}
			return err
		}
	}
	return nil
}

// DeleteBook consumes approval in the deletion itself. The prior image stays
// in history, but recovery cannot resurrect a pending request.
func (ed *Editor) DeleteBook(expected *int64) (core.Record, error) {
	return ed.deleteBook(expected, "")
}

// DeleteAfterDeparture is called in the same command as the last member's
// departure. No unclaimed name or earlier departure grants recovery rights.
func (ed *Editor) DeleteAfterDeparture() error {
	if ed.Actor.Via != core.Web {
		return &core.Error{Code: core.HumanOnly}
	}
	m, ok := ed.Get("member", ed.Actor.MemberID)
	if !ok || m.Data.String("status") != "left" || m.Data.String("_user_id") != ed.Actor.UserID {
		return &core.Error{Code: core.NotFound}
	}
	for _, row := range ed.List("member") {
		if row.Data.String("status") == "active" && row.Data["_user_id"] != nil {
			return &core.Error{Code: core.NeedsSecondApproval}
		}
	}
	book := ed.Book()
	_, err := ed.deleteBook(&book.Version, m.ID)
	return err
}

func (ed *Editor) deleteBook(expected *int64, recoveryMemberID string) (core.Record, error) {
	if ed.Actor.Via != core.Web {
		return core.Record{}, &core.Error{Code: core.HumanOnly}
	}
	current, err := ed.Check("book", ed.BookID, expected)
	if err != nil {
		return core.Record{}, err
	}
	next := core.Clone(current)
	next.DeletedAt = &ed.Now
	next.Data["pending_deletion"] = nil
	if recoveryMemberID != "" {
		next.Data["_recover_member_id"] = recoveryMemberID
	}
	return ed.record(&current, next, "delete")
}

// RestoreBook is reachable only through an AllowDeleted command. The book
// gate has already checked the seven-day deadline after acquiring its lock.
func (ed *Editor) RestoreBook() (core.Record, error) {
	if ed.Actor.Via != core.Web {
		return core.Record{}, &core.Error{Code: core.HumanOnly}
	}
	current := ed.Book()
	if current.DeletedAt == nil {
		return core.Record{}, core.Rule("no_pending_request")
	}
	next := core.Clone(current)
	next.DeletedAt = nil
	next.Data["pending_deletion"] = nil
	if id := current.Data.String("_recover_member_id"); id != "" {
		m, ok := ed.Get("member", id)
		if !ok || id != current.By || id != ed.Actor.MemberID || m.Data.String("status") != "left" || m.Data.String("_user_id") != ed.Actor.UserID {
			return core.Record{}, &core.Error{Code: core.NotFound}
		}
		m.Data["status"] = "active"
		if _, err := ed.Update(m, &m.Version, m.Data); err != nil {
			return core.Record{}, err
		}
		delete(next.Data, "_recover_member_id")
	}
	return ed.record(&current, next, "create")
}

func enabled(img *state.Image, bookID, digest string) bool {
	for _, r := range img.Records {
		if r.BookID == bookID && r.Kind == "invite" && r.DeletedAt == nil && r.PrivateTo == "" &&
			r.Data.Bool("enabled") && digest != "" && r.Data.String("_digest") == digest {
			return true
		}
	}
	return false
}

// InviteName is the maximum information available to an anonymous viewer.
// Only unclaimed names have an identifier.
type InviteName struct {
	ID, Name     string
	Color, Order int64
}

// Invitation is not a book View. Even the book ID is absent for non-members.
type Invitation struct {
	Title, StartDate, EndDate, InvitedBy, MyBookID string
	Names                                          []InviteName
}

// InviteCover resolves a digest and checks its current state again inside
// the same transaction as the cover, in case it was rotated concurrently.
func (e *Engine) InviteCover(ctx context.Context, digest string, viewer core.Actor) (Invitation, error) {
	var cover Invitation
	bookID, err := e.db.InviteBook(ctx, digest)
	if err != nil {
		return cover, diagnostic.At("changes", "find invitation", err)
	}
	err = e.db.Run(ctx, state.Scope{BookID: bookID, Clock: e.timeNow}, func(img *state.Image) (*state.Delta, error) {
		v := &View{BookID: bookID, Now: img.AsOf, engine: e, image: img}
		book, ok := v.Get("book", bookID)
		if !ok || !enabled(img, bookID, digest) {
			return nil, &core.Error{Code: core.NotFound}
		}
		cover.Title, cover.StartDate, cover.EndDate = book.Data.String("title"), book.Data.String("start_date"), book.Data.String("end_date")
		for _, i := range v.List("invite") {
			if i.Data.String("_digest") == digest {
				if author, found := v.Get("member", i.Data.String("_invited_by_member_id")); found {
					cover.InvitedBy = author.Data.String("name")
				}
			}
		}
		if cover.InvitedBy == "" {
			return nil, diagnostic.At("changes", "resolve invitation author", fs.ErrInvalid)
		}
		for _, r := range v.List("member") {
			if r.Data.String("status") != "active" {
				continue
			}
			color, _ := core.Int64(r.Data["color"])
			order, _ := core.Int64(r.Data["order"])
			name := InviteName{Name: r.Data.String("name"), Color: color, Order: order}
			if r.Data["_user_id"] == nil {
				name.ID = r.ID
			} else if viewer.Via == core.Web && core.ValidID(viewer.UserID) && viewer.UserID == r.Data.String("_user_id") {
				cover.MyBookID = bookID
			}
			cover.Names = append(cover.Names, name)
		}
		return nil, nil
	})
	if err != nil {
		return Invitation{}, diagnostic.At("changes", "read invitation", err)
	}
	return cover, nil
}

func (v *View) bound() bool {
	r, ok := v.Get("member", v.Actor.MemberID)
	return ok && r.Data.String("_user_id") == v.Actor.UserID && r.Data.String("status") == "active"
}

// Reserve the actual writer before the first operation. Command handlers can
// distinguish an existing binding, an unclaimed name and a new ID with Get.
func (v *View) joinIdentity(input core.Data, replay bool) error {
	if _, specified := input["member_id"]; specified && !core.ValidID(input.String("member_id")) {
		return core.Invalid("member_id")
	}
	for _, m := range v.List("member") {
		if m.Data.String("status") == "active" && m.Data.String("_user_id") == v.Actor.UserID {
			v.Actor.MemberID = m.ID
			return nil
		}
	}
	if replay {
		return &core.Error{Code: core.NotFound}
	}
	v.Actor.MemberID = input.String("member_id")
	if v.Actor.MemberID == "" {
		v.Actor.MemberID = core.NewID()
		return nil
	}
	m, ok := v.Get("member", v.Actor.MemberID)
	if !ok || m.Data.String("status") != "active" {
		return &core.Error{Code: core.NotFound}
	}
	if m.Data["_user_id"] != nil {
		return core.Rule("member_already_claimed")
	}
	return nil
}
