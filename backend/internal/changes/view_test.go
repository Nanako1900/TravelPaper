package changes_test

import (
	"errors"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestRenderAllKeepsVisibleOrderAndProjection(t *testing.T) {
	f := testkit.New()
	f.Engine.Project("entry", func(_ *changes.View, row core.Record) core.Data {
		return row.Data.Pick("name", "note")
	})
	first := f.Seed("entry", "", core.Data{"name": "甲", "_private": true})
	last := f.Seed("entry", "", core.Data{"name": "乙", "extra": true})
	other, private := first, last
	other.BookID, private.PrivateTo = core.NewID(), core.NewID()
	err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		if empty := v.RenderAll([]core.Record{other, private}); empty == nil || len(empty) != 0 {
			t.Fatal("invisible rows must result in an empty list")
		}
		rows := v.RenderAll([]core.Record{last, other, private, first})
		if len(rows) != 2 || rows[0]["name"] != "乙" || rows[1]["name"] != "甲" {
			t.Fatal("visible order changed")
		}
		for _, row := range rows {
			if note, ok := row["note"]; !ok || note != nil || len(row) != 2 {
				t.Fatal("list bypassed the record projection")
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestReplyDoesNotProjectAFailedWrite(t *testing.T) {
	f := testkit.New()
	f.Engine.Project("entry", func(*changes.View, core.Record) core.Data {
		t.Fatal("attempted to publish a partial write")
		return nil
	})
	r := f.Seed("entry", "", core.Data{})
	err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		cause := core.Invalid("name")
		reply, err := v.Reply(201, r, cause)
		if !errors.Is(err, cause) || reply != (changes.Result{}) {
			t.Fatal("lost failure or returned partial data")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
