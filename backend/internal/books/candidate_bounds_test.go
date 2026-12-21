package books

import (
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestCandidateStayBoundsRecheckHeldShrinkAndIgnoreDeletedItems(t *testing.T) {
	for _, where := range []string{"alternative", "original slot"} {
		t.Run(where, func(t *testing.T) {
			f := fixture()
			before := core.Clone(book(f))
			group := f.Propose(before, "end_date", "2026-12-31")
			choice := core.NewID()
			other := core.Data{"id": core.NewID(), "name": "小禾"}
			slot := core.Data{"name": "雾川", "cover_photo_id": nil}
			stay := core.Data{"check_in_date": "2026-12-30", "check_out_date": "2027-01-01"}
			if where == "alternative" {
				other["stay"] = stay
			} else {
				slot["stay"] = stay
			}
			item := f.Seed("item", "", core.Data{
				"type": "stay", "title": "阿树", "date": "2026-12-30", "chosen_candidate_id": choice, "_slot": slot,
				"candidates": []core.Data{{"id": choice, "name": "阿树"}, other},
			})
			op := f.Image.Groups[group].Pending[0]
			result := write(t, f, f.Request(), changes.Command{Name: "confirmChangeSet", Target: group})
			want := []core.Data{{"op_id": op.ID, "outcome": "skipped", "reason": "changed_since"}}
			if !reflect.DeepEqual(book(f), before) || f.Image.Groups[group].Status != "discarded" || !reflect.DeepEqual(core.Object(result.Body)["skipped"], want) {
				t.Fatal("held date change was not skipped after a hidden overnight stay was added")
			}
			item.DeletedAt = &item.CreatedAt
			f.Image.Records[item.Key] = item
			write(t, f, f.Request(), update(f, 1, core.Data{"end_date": "2026-12-31"}))
		})
	}
}
