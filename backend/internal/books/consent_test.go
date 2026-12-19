package books

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestArchiveMakesBookReadOnlyUntilAnyMemberUnarchives(t *testing.T) {
	f := fixture()
	other := second(f)
	archived := write(t, f, other, command(f, "archiveBook", 1))
	if !core.Object(archived.Body).Bool("archived") || book(f).Version != 2 || book(f).By != other.Actor.MemberID {
		t.Fatal("archive did not advance the book version and record its editor")
	}
	for _, cmd := range []changes.Command{
		update(f, 2, core.Data{"title": "星原"}),
		command(f, "archiveBook", 2), command(f, "requestBookDeletion", 2),
		command(f, "cancelBookDeletion", 2), command(f, "approveBookDeletion", 2),
		{Name: "patchMember", Target: f.Actor.MemberID, Version: new(int64(1)), Input: core.Data{"name": "团团"}},
		{Name: "revertChangeSet", Target: archived.GroupID},
	} {
		reject(t, f, f.Request(), cmd, &core.Error{Code: core.BookArchived})
	}
	if err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		_, err := Overview(v)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	unarchived := write(t, f, f.Request(), command(f, "unarchiveBook", 2))
	if core.Object(unarchived.Body)["archived"] != false || book(f).Version != 3 {
		t.Fatal("unarchive did not clear the flag and increase the version")
	}
	write(t, f, other, update(f, 3, core.Data{"title": "星原"}))
}

func TestPendingConsentRequiresDifferentApproverAndOnlyRequesterCanCancel(t *testing.T) {
	f := fixture()
	other := second(f)
	for _, action := range []string{"approveBookDeletion", "cancelBookDeletion"} {
		reject(t, f, f.Request(), command(f, action, 1), core.Rule("no_pending_request"))
	}
	started := write(t, f, other, command(f, "requestBookDeletion", 1))
	pending := core.Clone[any](core.Data{
		"requested_by_member_id": other.Actor.MemberID, "requested_at": f.Last.Now,
	})
	if !reflect.DeepEqual(core.Object(started.Body)["pending_deletion"], pending) ||
		!reflect.DeepEqual(book(f).Data["pending_deletion"], pending) || book(f).Version != 2 || book(f).DeletedAt != nil {
		t.Fatalf("invalid pending deletion: %+v", started.Body)
	}
	reject(t, f, f.Request(), command(f, "requestBookDeletion", 2), core.Rule("pending_request_exists"))
	reject(t, f, other, command(f, "approveBookDeletion", 2), &core.Error{Code: core.NeedsSecondApproval})
	reject(t, f, f.Request(), command(f, "cancelBookDeletion", 2), &core.Error{Code: core.Forbidden})
	cancelled := write(t, f, other, command(f, "cancelBookDeletion", 2))
	if core.Object(cancelled.Body)["pending_deletion"] != nil || book(f).Version != 3 || book(f).DeletedAt != nil {
		t.Fatalf("invalid cancellation: %+v", cancelled.Body)
	}
	reject(t, f, f.Request(), command(f, "approveBookDeletion", 3), core.Rule("no_pending_request"))
}

func TestDeletionRequiresCurrentConsentAndRestoreConsumesIt(t *testing.T) {
	f := fixture()
	other := second(f)
	write(t, f, f.Request(), command(f, "requestBookDeletion", 1))
	edited := write(t, f, other, update(f, 2, core.Data{"title": "星原"}))
	reject(t, f, other, command(f, "approveBookDeletion", 2), &core.Error{Code: core.VersionConflict, Current: edited.Body})
	approved := write(t, f, other, command(f, "approveBookDeletion", 3))
	deletedAt := f.Last.Now
	b := book(f)
	if b.DeletedAt == nil || !b.DeletedAt.Equal(deletedAt) || b.Version != 4 || b.By != other.Actor.MemberID ||
		b.Data["pending_deletion"] != nil || core.Object(approved.Body)["pending_deletion"] != nil ||
		f.Image.Groups[approved.GroupID].Ops[0].Action != "delete" || len(f.Image.Trash) != 0 {
		t.Fatalf("unexpected deletion: %+v", b)
	}
	if _, present := core.Object(approved.Body)["deleted_at"]; present {
		t.Fatal("deleted_at belongs only to the library entry")
	}
	reject(t, f, f.Request(), command(f, "cancelBookDeletion", 3), core.Invalid("If-Match"))
	reject(t, f, other, update(f, 4, core.Data{"title": "雾川"}), &core.Error{Code: core.NotFound})
	restore := changes.Command{Name: "cancelBookDeletion", Target: f.BookID}
	reject(t, f, changes.Request{Actor: fixture().Actor, BookID: f.BookID}, restore, &core.Error{Code: core.NotFound})
	entry := libraryEntry(t, f)
	if entry["deleted_at"] != deletedAt.Format(time.RFC3339Nano) || entry["pending_deletion"] != nil {
		t.Fatalf("unexpected deleted entry: %+v", entry)
	}
	restored := write(t, f, f.Request(), restore)
	if book(f).Version != 5 || book(f).DeletedAt != nil || core.Object(restored.Body)["pending_deletion"] != nil ||
		core.Object(restored.Body)["title"] != "星原" || f.Image.Groups[restored.GroupID].Ops[0].Action != "create" {
		t.Fatalf("unexpected restore: %+v", restored)
	}
	reject(t, f, other, command(f, "approveBookDeletion", 5), core.Rule("no_pending_request"))
}

func TestOnlyClaimedActiveAccountsVoteAndRecoveryExpires(t *testing.T) {
	f := fixture()
	for _, status := range []string{"removed", "left"} {
		f.Seed("member", "", core.Data{"status": status, "_user_id": core.NewID()})
	}
	f.Seed("member", "", core.Data{"name": "小禾", "status": "active", "_user_id": nil, "order": 2, "color": 1})
	removed := write(t, f, f.Request(), command(f, "requestBookDeletion", 1))
	b := book(f)
	if b.Version != 2 || b.DeletedAt == nil || b.Data["pending_deletion"] != nil || f.Image.Groups[removed.GroupID].Ops[0].Action != "delete" {
		t.Fatalf("expected immediate deletion: %+v", b)
	}
	err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(*changes.View) error {
		t.Fatal("ordinary read saw a deleted book")
		return nil
	})
	if e, ok := errors.AsType[*core.Error](err); !ok || e.Code != core.NotFound {
		t.Fatalf("unexpected read error %v", err)
	}
	at := time.Now().UTC().Add(-7 * 24 * time.Hour)
	b.DeletedAt = &at
	f.Image.Records[b.Key] = b
	reject(t, f, f.Request(), changes.Command{Name: "cancelBookDeletion", Target: f.BookID}, &core.Error{Code: core.NotFound})
	if err = f.Engine.Books(t.Context(), f.Actor, false, func(*changes.View) error {
		t.Fatal("expired book reached the library")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestApprovalFailsIfRequesterNoLongerHasAnActiveBinding(t *testing.T) {
	for _, status := range []string{"left", "removed", "unclaimed", "missing"} {
		t.Run(status, func(t *testing.T) {
			f := fixture()
			other := second(f)
			write(t, f, f.Request(), command(f, "requestBookDeletion", 1))
			key := core.Key{Kind: "member", ID: f.Actor.MemberID}
			switch status {
			case "unclaimed":
				f.Image.Records[key].Data["_user_id"] = nil
			case "missing":
				delete(f.Image.Records, key)
			default:
				f.Image.Records[key].Data["status"] = status
			}
			reject(t, f, other, command(f, "approveBookDeletion", 2), core.Rule("no_pending_request"))
		})
	}
}

func TestDeletionAndRecoveryAreWebOnlyEvenWithWriteAccess(t *testing.T) {
	f := fixture()
	req := second(f)
	req.Actor.Via, req.Actor.AIConnectionID = core.MCP, core.NewID()
	req.Actor.Connection = &core.Connection{BookIDs: []string{f.BookID}, Write: true}
	reject(t, f, req, command(f, "requestBookDeletion", 1), &core.Error{Code: core.HumanOnly})
	write(t, f, f.Request(), command(f, "requestBookDeletion", 1))
	reject(t, f, req, command(f, "approveBookDeletion", 2), &core.Error{Code: core.HumanOnly})
	reject(t, f, req, command(f, "cancelBookDeletion", 2), &core.Error{Code: core.HumanOnly})
	web := req
	web.Actor.Via, web.Actor.AIConnectionID, web.Actor.Connection = core.Web, "", nil
	write(t, f, web, command(f, "approveBookDeletion", 2))
	reject(t, f, req, changes.Command{Name: "cancelBookDeletion", Target: f.BookID}, &core.Error{Code: core.HumanOnly})
}

func TestSameKeyDeletionRetryReturnsLastVersionOnlyToActiveMember(t *testing.T) {
	for _, action := range []string{"requestBookDeletion", "approveBookDeletion"} {
		t.Run(action, func(t *testing.T) {
			f := fixture()
			req := f.Request()
			if action == "approveBookDeletion" {
				req = second(f)
				write(t, f, f.Request(), command(f, "requestBookDeletion", 1))
			}
			cmd := command(f, action, book(f).Version)
			req.IdempotencyKey = "sample"
			deleted := write(t, f, req, cmd)
			before := core.Clone(book(f))
			again := write(t, f, req, cmd)
			if before.DeletedAt == nil || !reflect.DeepEqual(book(f), before) || deleted.GroupID != again.GroupID ||
				!reflect.DeepEqual(core.Object(deleted.Body), core.Object(again.Body)) {
				t.Fatalf("unexpected deletion replay: %+v", again)
			}
			f.Image.Records[core.Key{Kind: "member", ID: req.Actor.MemberID}].Data["status"] = "left"
			reject(t, f, req, cmd, &core.Error{Code: core.NotFound})
		})
	}
}
