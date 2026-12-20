package changes_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestExportJournalOmitsPurgedAndProposedImagesWithoutMutatingMemberHistory(t *testing.T) {
	for _, status := range []string{"partially_reverted", "held", "discarded"} {
		t.Run(status, func(t *testing.T) {
			f := testkit.New()
			sourceURL := "https://example.org/book-only"
			hidden := f.Seed("attachment", "", core.Data{"role": "photo", "photo": core.Data{"origin": "external", "source_url": sourceURL}})
			delete(f.Image.Records, hidden.Key)
			book := f.Image.Records[core.Key{Kind: "book", ID: f.BookID}]
			with := core.Clone(book)
			with.Data["cover_photo_id"] = hidden.ID
			previous := core.Clone(book)
			previous.Data["cover_photo_id"] = core.NewID()
			ops := []state.Operation{
				{ID: core.NewID(), Seq: 1, After: hidden, Action: "create", Fields: []core.Data{{"name": "photo", "after": hidden.Data["photo"]}}},
				{ID: core.NewID(), Seq: 2, After: with, Before: &previous, Action: "update", Fields: []core.Data{{"name": "cover_photo_id", "before": previous.Data["cover_photo_id"], "after": hidden.ID}}},
			}
			group := &state.Group{ID: core.NewID(), BookID: f.BookID, Via: core.MCP, Status: status, Summary: &sourceURL}
			wantStatus := status
			if status == "partially_reverted" {
				group.Ops = ops
				f.Image.Reversed[ops[1].ID] = core.NewID()
				wantStatus = "reverted"
			} else {
				group.Pending = ops
			}
			f.Image.Groups[group.ID] = group
			err := f.Engine.ReadSnapshots(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
				member, err := v.Change(group.ID)
				if err != nil {
					return err
				}
				original, err := json.Marshal(member)
				if err != nil {
					return err
				}
				if !bytes.Contains(original, []byte(sourceURL)) || !bytes.Contains(original, []byte(hidden.ID)) {
					t.Fatal("member fixture missing the restricted data")
				}
				filtered, err := v.ForExport().Change(group.ID)
				if err != nil {
					return err
				}
				got, err := json.Marshal(filtered)
				if err != nil {
					return err
				}
				if filtered["summary"] != nil || filtered["op_count"] != 1 || filtered["status"] != wantStatus ||
					bytes.Contains(got, []byte(hidden.ID)) || bytes.Contains(got, []byte(sourceURL)) ||
					!bytes.Contains(got, []byte(previous.Data.String("cover_photo_id"))) {
					t.Fatal("export did not isolate the visible portion of a mixed change set")
				}
				after, err := v.Change(group.ID)
				if err != nil {
					return err
				}
				raw, err := json.Marshal(after)
				if err != nil {
					return err
				}
				if !bytes.Equal(raw, original) {
					t.Fatal("export modified ordinary history")
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
