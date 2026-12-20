package publicbook_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func candidatePair(r core.Record) (string, string) {
	a, b := core.NewID(), core.NewID()
	r.Data["candidates"] = []any{
		core.Data{"id": a, "name": "雾川"},
		core.Data{"id": b, "name": "星原", "links": []any{core.Data{"url": source + "candidate"}}},
	}
	r.Data["decide_by"] = "2026-12-27"
	return a, b
}

func noCandidateDetails(t *testing.T, body core.Data, ids ...string) {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range append(ids, "candidates", "chosen_candidate_id", "decide_by", "2026-12-27", source+"candidate") {
		if bytes.Contains(b, []byte(value)) {
			t.Fatalf("candidate detail %s in public view", value)
		}
	}
}

func TestUndecidedShowsOnlyPlaceholderAndConcealsAllCandidatePhotos(t *testing.T) {
	f := fixture()
	// Even if other fields of an existing item remain populated, an
	// undecided slot cannot disclose any of them as the chosen option.
	row := ticket(f)
	a, b := candidatePair(row)
	p := addPhoto(f, "candidate", a, "own")
	q := addPhoto(f, "candidate", b, "own")
	direct := addPhoto(f, "item", row.ID, "own")
	finalize(t, f)
	for _, mode := range []string{"live", "final"} {
		body, files := project(t, f, mode, core.Data{"stay_names": true})
		noCandidateDetails(t, body, a, b, p.ID, q.ID, direct.ID)
		if len(files) != 0 {
			t.Fatal("undecided slot exposed a file")
		}
		item := list(t, list(t, body, "days")[0], "items")[0]
		equalJSON(t, item, core.Data{"id": row.ID, "type": "transport", "time": row.Data["time"],
			"title": row.Data["title"], "undecided": true, "withheld": false, "highlight": true,
			"note": nil, "transport": nil, "place": nil, "stay": nil, "links": []core.Data{}, "photo": nil})
	}
}

func TestPublicCandidatePhotoMustStillBeChosenInBothVersions(t *testing.T) {
	f := fixture()
	stay := hotel(f)
	a, b := candidatePair(stay)
	stay.Data["chosen_candidate_id"] = b
	firstPhoto := addPhoto(f, "candidate", a, "own")
	selectedPhoto := addPhoto(f, "candidate", b, "own")
	finalize(t, f)
	show := core.Data{"stay_names": true}
	check := func(mode string, include core.Data, expectedID string, undecided bool) {
		t.Helper()
		body, files := project(t, f, mode, include)
		noCandidateDetails(t, body, a, b)
		item := list(t, list(t, body, "days")[0], "items")[0]
		if item.Bool("undecided") != undecided || item.Bool("withheld") == include.Bool("stay_names") {
			t.Fatal("wrong decision or stay disclosure")
		}
		if expectedID == "" {
			if item["photo"] != nil || len(files) != 0 {
				t.Fatal("former choice, placeholder or hidden stay exposed a photo")
			}
			return
		}
		equalJSON(t, item["photo"], expectedPhoto(expectedID, "own"))
		if len(files) != 1 || files[expectedID].ID != expectedID {
			t.Fatal("only the chosen photo may be fetched")
		}
	}
	check("live", nil, "", false)
	check("final", nil, "", false)
	check("live", show, selectedPhoto.ID, false)
	check("final", show, selectedPhoto.ID, false)
	revise(f, stay.Key, func(r *core.Record) { r.Data["chosen_candidate_id"] = a })
	check("live", show, firstPhoto.ID, false)
	check("final", show, "", false)
	revise(f, stay.Key, func(r *core.Record) { r.Data["chosen_candidate_id"] = nil })
	check("live", show, "", true)
	check("live", nil, "", true)
	check("final", show, "", false)
}

func TestPublicCoverCannotReuseUndisclosedCandidateOrBookOnlyBytes(t *testing.T) {
	for _, kind := range []string{"candidate", "external", "ai_generated"} {
		for _, field := range []string{"_object", "_digest"} {
			t.Run(kind+field, func(t *testing.T) {
				f := fixture()
				cover := addPhoto(f, "book", f.BookID, "own")
				row := ticket(f)
				var hidden core.Record
				if kind == "candidate" {
					a, b := candidatePair(row)
					row.Data["chosen_candidate_id"] = a
					hidden = addPhoto(f, "candidate", b, "own")
				} else {
					hidden = addPhoto(f, "day", first, kind)
				}
				finalize(t, f)
				revise(f, hidden.Key, func(r *core.Record) { r.Data[field] = cover.Data[field] })
				for _, mode := range []string{"live", "final"} {
					body, files := project(t, f, mode, core.Data{"stay_names": true})
					if body["cover_photo"] != nil || len(files) != 0 {
						t.Fatal("duplicate bytes disclosed via cover")
					}
				}
			})
		}
	}
}

func TestFinalCoverSharingAChosenPhotoLosesAccessOnReselection(t *testing.T) {
	f := fixture()
	row := ticket(f)
	a, b := candidatePair(row)
	row.Data["chosen_candidate_id"] = a
	photo := addPhoto(f, "candidate", a, "own")
	cover := addPhoto(f, "book", f.BookID, "own")
	cover.Data["_object"], cover.Data["_digest"] = photo.Data["_object"], photo.Data["_digest"]
	finalize(t, f)
	body, files := project(t, f, "final", nil)
	if files[cover.ID].ID != cover.ID || body["cover_photo"] == nil {
		t.Fatal("an independently permitted own cover should be visible")
	}
	revise(f, row.Key, func(r *core.Record) { r.Data["chosen_candidate_id"] = b })
	body, files = project(t, f, "final", nil)
	if body["cover_photo"] != nil || len(files) != 0 {
		t.Fatal("cover still exposed the former choice's image")
	}
}
