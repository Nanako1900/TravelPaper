package attachments

import (
	"context"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestCandidatePhotoBoundsRejectBeforeFirstDownload(t *testing.T) {
	for _, tc := range []struct {
		name            string
		chosen, inBatch bool
	}{
		{"undecided", false, false},
		{"chosen", true, false},
		{"new in this batch", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, r := fakeService()
			req := mcpWriter(r.f)
			item := newPhotoTarget(s, "stay")
			choice := core.NewID()
			item.Input["candidates"] = []core.Data{{"id": choice, "name": "小禾"}, {"id": core.NewID(), "name": "阿树"}}
			if tc.chosen {
				item.Input["chosen_candidate_id"] = choice
				item.Input["_slot"] = core.Data{"name": item.Input["title"], "cover_photo_id": nil}
				item.Input["title"] = "小禾"
			}
			in := remotePhoto(t, target("item", item.ReservedID))
			s.remote = func(context.Context, string) ([]byte, string, error) {
				t.Fatal("unexpected download before the entire batch was authorized")
				return nil, "", nil
			}

			ops := []changes.Command{{Name: "addPhoto"}, {Name: "addPhoto"}}
			if tc.inBatch {
				ops = append([]changes.Command{item}, ops...)
			} else {
				r.f.Seed("item", item.ReservedID, item.Input)
				_, err := s.Upload(t.Context(), req, true, reader(in))
				fail(t, err, core.Invalid("target"))
			}
			// A valid first photo must not trigger a download when a later
			// photo targets the slot instead of one of its candidates.
			photos := map[int]Upload{len(ops) - 2: remotePhoto(t, target("book", req.BookID)), len(ops) - 1: in}
			_, err := s.ApplyWithPhotos(t.Context(), req, ops, "", photos)
			fail(t, err, core.Invalid("target"))
			if len(r.events)+len(r.f.Image.Groups)+len(r.f.Image.Snapshots) != 0 {
				t.Fatal("invalid target touched storage or committed a change")
			}
		})
	}
}

func TestCandidatePhotoBoundsLeaveItemVouchersAlone(t *testing.T) {
	f := fixture()
	item := f.Seed("item", "", core.Data{
		"type": "stay", "title": "雾川", "date": firstDay,
		"candidates": []core.Data{{"id": core.NewID(), "name": "小禾"}, {"id": core.NewID(), "name": "阿树"}},
	})
	dst := target("item", item.ID)
	add(t, f, upload(dst, false))
	photo := upload(dst, true)
	core.Object(photo.Input["photo"])["origin"] = "ai_generated"
	reject(t, f, f.Request(), photo, core.Invalid("target"))
}
