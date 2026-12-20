package itinerary

import (
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestItemSelectsItsOwnPhotoAndRefusesRestrictedSecondaryOnEditAndUndo(t *testing.T) {
	f := fixture()
	id := idOf(run(t, f, createInput(core.Data{"type": "sight"})))
	other := idOf(run(t, f, createInput(nil)))
	change := run(t, f, command("patchItem", id, 1, core.Data{"type": "shop"}))
	add := func(target, role, origin string) string {
		row := f.Seed("attachment", "", core.Data{"role": role, "target": core.Data{"type": "item", "id": target}, "photo": core.Data{"origin": origin}, "visibility": "book"})
		row.CreatedAt = time.Unix(int64(len(f.Image.Records)), 0)
		f.Image.Records[row.Key] = row
		return row.ID
	}
	own := add(id, "photo", "own")
	ai := add(id, "photo", "ai_generated")
	ticket := add(id, "voucher", "")
	elsewhere := add(other, "photo", "own")
	reject(t, f, command("patchItem", id, 2, core.Data{"cover_photo_id": elsewhere}), &core.Error{Code: core.NotFound})
	reject(t, f, command("patchItem", id, 2, core.Data{"type": "sight", "cover_photo_id": own}), core.Rule("photo_origin_restricted"))
	revert(t, f, change.GroupID, "skipped")
	got := get(t, f, id)
	if got["type"] != "shop" || got["cover_photo_id"] != own {
		t.Fatalf("default or replay: %v", got)
	}
	equalJSON(t, got["photo_ids"], []any{own, ai})
	equalJSON(t, got["attachment_ids"], []any{ticket})
	selected := run(t, f, command("patchItem", id, 2, core.Data{"cover_photo_id": ai}))
	if core.Object(selected.Body)["cover_photo_id"] != ai {
		t.Fatal("explicit selection lost")
	}
}

func TestMCPItemDeletionReturnsCommittedVersionAfterCoverDetach(t *testing.T) {
	f := fixture()
	attachments.Register(f.Engine)
	id := idOf(run(t, f, createInput(nil)))
	photo := f.Seed("attachment", "", core.Data{"role": "photo", "target": core.Data{"type": "item", "id": id}, "visibility": "book"})
	run(t, f, command("patchItem", id, 1, core.Data{"cover_photo_id": photo.ID}))
	req := f.Request()
	req.Actor.Via = core.MCP
	req.Actor.AIConnectionID = core.NewID()
	req.Actor.Connection = &core.Connection{BookIDs: []string{f.BookID}, ClientName: "mock", Write: true}
	deleted, err := f.Engine.Execute(t.Context(), req, command("deleteItem", id, 2, nil))
	if err != nil {
		t.Fatal(err)
	}
	row := itemRow(f, id)
	if row.DeletedAt == nil || row.Version != 4 || f.Image.Records[photo.Key].DeletedAt == nil || deleted.Status != 204 {
		t.Fatalf("incorrect delete: %#v", row)
	}
	equalJSON(t, deleted.Body, core.Data{"id": id, "version": row.Version, "deleted": true})
}
