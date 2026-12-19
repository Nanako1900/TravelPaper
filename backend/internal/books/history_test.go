package books

import (
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func skipped(t *testing.T, f *testkit.Fixture, req changes.Request, group string) {
	t.Helper()
	original := core.Clone(book(f))
	opID := f.Image.Groups[group].Ops[0].ID
	cmd := changes.Command{Name: "revertChangeSet", Target: group, Input: core.Data{"op_ids": []string{opID}}}
	result, err := f.Engine.Execute(t.Context(), req, cmd)
	body := core.Object(result.Body)
	want := []core.Data{{"op_id": opID, "outcome": "skipped", "reason": "changed_since"}}
	if err != nil || result.GroupID != "" || body["change_set"] != nil || !reflect.DeepEqual(body["results"], want) ||
		!reflect.DeepEqual(book(f), original) || f.Image.Reversed[opID] != "" {
		t.Fatalf("unsafe book operation was not skipped: %+v, %v", result, err)
	}
}

func TestRevertCannotDeleteCreatedOrRestoredBookOrChangeConsent(t *testing.T) {
	f := fixture()
	created := write(t, f, changes.Request{Actor: f.Actor}, changes.Command{Name: "createBook", Input: input()})
	f.BookID = core.Object(created.Body).String("id")
	other := second(f)
	skipped(t, f, other, created.GroupID)
	started := write(t, f, f.Request(), command(f, "requestBookDeletion", 1))
	skipped(t, f, other, started.GroupID)
	cancelled := write(t, f, f.Request(), command(f, "cancelBookDeletion", 2))
	skipped(t, f, f.Request(), cancelled.GroupID)
	write(t, f, f.Request(), command(f, "requestBookDeletion", 3))
	write(t, f, other, command(f, "approveBookDeletion", 4))
	restored := write(t, f, other, changes.Command{Name: "cancelBookDeletion", Target: f.BookID})
	skipped(t, f, other, restored.GroupID)
}

func TestOrdinaryBookPatchCanBeUndoneAndRedoneWithoutAlteringConsent(t *testing.T) {
	f := fixture()
	other := second(f)
	write(t, f, f.Request(), command(f, "requestBookDeletion", 1))
	before := core.Clone(book(f))
	edited := write(t, f, other, update(f, 2, core.Data{"title": "星原", "end_date": "2027-01-02"}))
	after := core.Clone(book(f))
	inverse := write(t, f, f.Request(), changes.Command{Name: "revertChangeSet", Target: edited.GroupID})
	if !reflect.DeepEqual(book(f).Data, before.Data) || book(f).Version != 4 || book(f).By != f.Actor.MemberID {
		t.Fatalf("incorrect inverse: %+v", book(f))
	}
	write(t, f, other, changes.Command{Name: "revertChangeSet", Target: inverse.GroupID})
	if !reflect.DeepEqual(book(f).Data, after.Data) || book(f).Version != 5 || book(f).By != other.Actor.MemberID {
		t.Fatalf("incorrect redo: %+v", book(f))
	}
}

func TestRevertRechecksItineraryAndCoverInCurrentBook(t *testing.T) {
	f := fixture()
	extended := write(t, f, f.Request(), update(f, 1, core.Data{"end_date": "2027-01-02"}))
	f.Seed("item", "", core.Data{"date": "2027-01-02", "title": "星原"})
	skipped(t, f, f.Request(), extended.GroupID)
	photo := f.Seed("attachment", "", core.Data{"role": "photo", "visibility": "book", "target": core.Data{"type": "book", "id": f.BookID}})
	write(t, f, f.Request(), update(f, 2, core.Data{"cover_photo_id": photo.ID}))
	cleared := write(t, f, f.Request(), update(f, 3, core.Data{"cover_photo_id": nil}))
	delete(f.Image.Records, photo.Key)
	skipped(t, f, f.Request(), cleared.GroupID)
}

func TestHeldBookImagesMustStillBeValidEditsAtConfirmation(t *testing.T) {
	f := fixture()
	for _, tc := range []struct {
		label string
		alter func(*core.Record)
	}{
		{"foreign key", func(r *core.Record) { r.ID = core.NewID() }},
		{"private", func(r *core.Record) { r.PrivateTo = f.Actor.UserID }},
		{"approval", func(r *core.Record) { r.Data["pending_deletion"] = core.Data{"requested_by_member_id": core.NewID()} }},
		{"unknown field", func(r *core.Record) { r.Data["_user_id"] = core.NewID() }},
		{"removed field", func(r *core.Record) { delete(r.Data, "pending_deletion") }},
		{"field substitution", func(r *core.Record) { delete(r.Data, "pending_deletion"); r.Data["me"] = core.NewID() }},
		{"combined archive", func(r *core.Record) { r.Data["archived"] = true }},
		{"invalid flag", func(r *core.Record) { r.Data["archived"] = nil }},
		{"invalid title", func(r *core.Record) { r.Data["title"] = " " }},
		{"invalid dates", func(r *core.Record) { r.Data["end_date"] = "2026-01-01" }},
		{"invalid cover", func(r *core.Record) { r.Data["cover_photo_id"] = "x" }},
	} {
		t.Run(tc.label, func(t *testing.T) {
			b := core.Clone(book(f))
			group := f.Propose(b, "title", "星原")
			op := &f.Image.Groups[group].Pending[0]
			tc.alter(&op.After)
			result := write(t, f, f.Request(), changes.Command{Name: "confirmChangeSet", Target: group})
			want := []core.Data{{"op_id": op.ID, "outcome": "skipped", "reason": "changed_since"}}
			if !reflect.DeepEqual(book(f), b) || f.Image.Groups[group].Status != "discarded" || !reflect.DeepEqual(core.Object(result.Body)["skipped"], want) {
				t.Fatalf("invalid proposal applied: %+v", result.Body)
			}
		})
	}
}

func TestValidHeldPatchAndStandaloneArchiveCanBeConfirmed(t *testing.T) {
	f := fixture()
	for _, tc := range []struct {
		key   string
		value any
	}{{"title", "星原"}, {"archived", true}} {
		before := book(f)
		group := f.Propose(before, tc.key, tc.value)
		result := write(t, f, f.Request(), changes.Command{Name: "confirmChangeSet", Target: group})
		if result.GroupID != group || book(f).Version != before.Version+1 || book(f).Data[tc.key] != tc.value || f.Image.Groups[group].Status != "applied" {
			t.Fatalf("valid held edit failed: %+v", result)
		}
	}
}

func TestRevertingUnarchiveStopsEarlierEditsInTheSameGroup(t *testing.T) {
	f := fixture()
	rename := changes.Command{
		Name: "patchMember", Target: f.Actor.MemberID, Version: new(int64(1)),
		Input: core.Data{"name": "团团"},
	}
	first := write(t, f, f.Request(), rename)
	write(t, f, f.Request(), command(f, "archiveBook", 1))
	appendToFirst := f.Request()
	appendToFirst.GroupID = first.GroupID
	write(t, f, appendToFirst, command(f, "unarchiveBook", 2))
	reverted := write(t, f, f.Request(), changes.Command{Name: "revertChangeSet", Target: first.GroupID})
	ops := f.Image.Groups[first.GroupID].Ops
	want := []core.Data{
		{"op_id": ops[0].ID, "outcome": "skipped", "reason": "changed_since"},
		{"op_id": ops[1].ID, "outcome": "reverted", "reason": nil},
	}
	person := f.Image.Records[core.Key{Kind: "member", ID: f.Actor.MemberID}]
	if !book(f).Data.Bool("archived") || person.Data["name"] != "团团" || !reflect.DeepEqual(core.Object(reverted.Body)["results"], want) {
		t.Fatalf("reverting unarchive did not stop writes: %+v", reverted)
	}
}
