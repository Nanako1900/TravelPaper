package expenses

import (
	"errors"
	"io/fs"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestListSortAndIntersectionAcrossAllFilterKinds(t *testing.T) {
	f := example()
	me, peer, guest := f.Actor.MemberID, f.peer.MemberID, f.guest
	x := f.Seed("item", "", core.Data{"title": "雾川"})
	y := f.Seed("item", "", core.Data{"title": "星原"})
	makeRow := func(day, cat, item, payer, participant, status string, hour int) string {
		in := core.Data{"date": day, "category": cat, "item_id": item, "payers": []any{paid(payer, 4620)}, "split": split("subset", person(participant))}
		if status != "" {
			tr := refund(guest)
			tr["status"] = status
			in["tax_refund"] = tr
		}
		r := f.row(idOf(f.run(t, f.Actor, add(in))))
		r.CreatedAt = time.Date(2026, 12, 30, hour, 0, 0, 0, time.UTC)
		f.Image.Records[r.Key] = r
		return r.ID
	}
	a := makeRow("2026-12-29", "food", x.ID, me, peer, "pending_customs", 12)
	b := makeRow("2026-12-30", "shop", y.ID, guest, me, "", 11)
	c := makeRow("2026-12-30", "food", x.ID, peer, guest, "failed", 10)
	d := makeRow("2026-12-30", "shop", y.ID, me, peer, "customs_confirmed", 10)
	first, second := max(c, d), min(c, d)
	f.read(t, f.Actor, func(v *changes.View) {
		for _, tc := range []struct {
			query core.Data
			want  []string
		}{
			{nil, []string{b, first, second, a}},
			{core.Data{"date": "2026-12-29"}, []string{a}},
			{core.Data{"category": "food"}, []string{c, a}},
			{core.Data{"member_id": me}, []string{b, d, a}},
			{core.Data{"member_id": guest}, []string{b, c}},
			{core.Data{"item_id": y.ID}, []string{b, d}},
			{core.Data{"tax_refund": "any"}, []string{first, second, a}},
			{core.Data{"tax_refund": "failed"}, []string{c}},
			{core.Data{"member_id": peer, "item_id": y.ID, "date": "2026-12-30", "category": "shop", "tax_refund": "customs_confirmed"}, []string{d}},
			{core.Data{"tax_refund": "failed", "category": "shop"}, []string{}},
			{core.Data{"member_id": core.NewID()}, []string{}},
		} {
			checkIDs(t, v, tc.query, tc.want)
		}
	})
}

func checkIDs(t *testing.T, v *changes.View, query core.Data, want []string) {
	t.Helper()
	rows, err := List(v, query)
	if err != nil || rows == nil {
		t.Fatalf("filter %v: %v, %v", query, rows, err)
	}
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.String("id")
		d, getErr := Get(v, ids[i])
		if getErr != nil {
			t.Fatal(getErr)
		}
		same(t, row, d)
	}
	same(t, ids, want)
}

func TestFilterValidation(t *testing.T) {
	f := example()
	f.read(t, f.Actor, func(v *changes.View) {
		for k, value := range (core.Data{"date": "2026-02-29", "category": "meal", "item_id": "", "member_id": 4, "tax_refund": "none", "extra": "shop"}) {
			rows, err := List(v, core.Data{k: value})
			if rows != nil {
				t.Fatal("invalid filter returned rows")
			}
			if k == "extra" {
				k = "query"
			}
			problem(t, err, core.Invalid(k))
		}
	})
}

func TestReadAllowlistAndInvalidStoredData(t *testing.T) {
	f := example()
	created := f.run(t, f.Actor, add(nil))
	id := idOf(created)
	d := f.row(id).Data
	d["extra"], d["effective"], d["attachment_ids"] = "雾川", yen(1), []any{core.NewID()}
	same(t, f.get(t, f.Actor, id), created.Body)
	d["amount"] = yen(-1)
	f.read(t, f.Actor, func(v *changes.View) {
		row, err := Get(v, id)
		if row != nil || !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("malformed row returned %v and %v", row, err)
		}
		rows, err := List(v, nil)
		if rows != nil || !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("malformed list returned %v and %v", rows, err)
		}
	})
	res, err := f.Engine.Execute(t.Context(), f.Request(), remove(id, 2))
	if !errors.Is(err, fs.ErrInvalid) || res != (changes.Result{}) {
		t.Fatalf("malformed conflict returned %v and %v", res, err)
	}
}
