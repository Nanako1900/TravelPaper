package attachments

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func inlinePhoto(t *testing.T, date string) Upload {
	t.Helper()
	in := picture(t)
	in.Target, in.Photo = target("day", date), credit()
	return in
}

func TestInlinePhotoBatchVerifiesDuplicatesAndKeepsOnlyAdoptedObjects(t *testing.T) {
	for _, held := range []bool{false, true} {
		s, r := fakeService()
		req := mcpWriter(r.f)
		req.Actor.Connection.HoldChanges = held
		ops := []changes.Command{{Name: "addPhoto"}, {Name: "addPhoto"}}
		photos := map[int]Upload{0: inlinePhoto(t, firstDay), 1: inlinePhoto(t, "2026-12-02")}
		res, err := s.ApplyWithPhotos(t.Context(), req, ops, "示例之旅", photos)
		if err != nil || !core.ValidID(res.GroupID) || len(r.data) != 1 || len(r.reserved) != 0 || !slices.Equal(r.events, []string{"stage", "put", "get", "finish"}) {
			t.Fatalf("duplicate or missing object: held=%t events=%v err=%v", held, r.events, err)
		}
		if ops[0].ObjectKey != "" || ops[1].Input != nil {
			t.Fatal("mutated caller commands")
		}
		group := r.f.Image.Groups[res.GroupID]
		if held {
			if res.Status != 202 || len(group.Pending) != 2 || len(group.Ops) != 0 || len(r.f.Image.Records) != 2 {
				t.Fatal("partial application during review")
			}
			apply(t, r.f, r.f.Request(), changes.Command{Name: "confirmChangeSet", Target: res.GroupID})
			group = r.f.Image.Groups[res.GroupID]
		}
		if len(group.Ops) != 2 {
			t.Fatal("expected one change set with two photos")
		}
		for i, op := range group.Ops {
			row := r.f.Image.Records[op.After.Key]
			if row.Data["role"] != "photo" || core.Object(row.Data["target"]).String("id") != photos[i].Target.String("id") || r.data[row.Data.String("_object")] == nil {
				t.Fatal("photo not attached to its requested day")
			}
		}
	}
}

func TestInlineBatchReleasesStagedFilesOnLateFailureOrRevocation(t *testing.T) {
	for _, revoke := range []bool{false, true} {
		s, r := fakeService()
		req := mcpWriter(r.f)
		want := &core.Error{Code: core.NotFound}
		if revoke {
			r.afterPut = func() { req.Actor.Connection.Write = false }
			want = &core.Error{Code: core.Forbidden}
		}
		ops := []changes.Command{{Name: "addPhoto"}, {Name: "addPhoto"}}
		photos := map[int]Upload{0: inlinePhoto(t, firstDay), 1: inlinePhoto(t, "2026-12-04")}
		_, err := s.ApplyWithPhotos(t.Context(), req, ops, "", photos)
		fail(t, err, want)
		if len(r.data) != 0 || len(r.reserved) != 0 || len(r.f.Image.Groups) != 0 || len(r.f.Image.Records) != 2 || !slices.Equal(r.events, []string{"stage", "put", "finish", "delete"}) {
			t.Fatalf("late failure left files or business writes: %v", r.events)
		}
	}
}

func TestPhotoBatchRejectsRemoteUnmappedOrExcessInputsBeforeIO(t *testing.T) {
	s, r := fakeService()
	req := mcpWriter(r.f)
	s.remote = func(context.Context, string) ([]byte, string, error) {
		t.Fatal("batch fetched remote URL")
		return nil, "", nil
	}
	in := inlinePhoto(t, firstDay)
	cmd := changes.Command{Name: "addPhoto"}
	ops := []changes.Command{cmd}
	check := func(commands []changes.Command, data map[int]Upload, field string) {
		t.Helper()
		_, err := s.ApplyWithPhotos(t.Context(), req, commands, "", data)
		fail(t, err, core.Invalid(field))
	}
	remote := in
	remote.Data, remote.Remote = nil, remote.Photo.String("source_url")
	check(ops, map[int]Upload{0: remote}, "data_base64")
	check(ops, map[int]Upload{1: in}, "ops")
	check(ops, map[int]Upload{0: in, 1: in}, "ops")
	check([]changes.Command{{Name: "uploadAttachment"}}, map[int]Upload{0: in}, "ops")
	excess := make(map[int]Upload)
	for i := range 17 {
		excess[i] = in
	}
	check(slices.Repeat(ops, 17), excess, "ops")
	req.Actor.Connection.Write = false
	_, err := s.ApplyWithPhotos(t.Context(), req, ops, "", map[int]Upload{0: remote})
	fail(t, err, &core.Error{Code: core.Forbidden})
	req.Actor.Connection.Write = true
	for range cap(s.uploads) {
		s.uploads <- struct{}{}
	}
	_, err = s.ApplyWithPhotos(t.Context(), req, ops, "", map[int]Upload{0: in})
	fail(t, err, &core.Error{Code: core.RateLimited})
	if len(r.events) != 0 || len(r.f.Image.Groups) != 0 {
		t.Fatal("invalid input touched storage")
	}
}

func TestBatchRejectsNeedForUnknownUpload(t *testing.T) {
	s, r := fakeService()
	_, err := s.commitUploads(t.Context(), mcpWriter(r.f), nil, func() (changes.Result, error) {
		return changes.Result{}, &changes.NeedObject{Key: core.NewID(), UploadKey: core.NewID()}
	})
	if !errors.Is(err, fs.ErrInvalid) || len(r.events) != 0 {
		t.Fatal("unknown upload must not touch storage")
	}
}
