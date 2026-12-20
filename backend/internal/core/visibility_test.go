package core

import "testing"

func TestIllustrationsFailClosedOutsideTheBook(t *testing.T) {
	r := Record{Key: Key{Kind: "attachment"}, Data: Data{"role": "photo"}}
	if !BookOnlyPhoto(r) {
		t.Fatal("missing metadata")
	}
	for origin, want := range map[string]bool{"own": false, "external": true, "ai_generated": true, "": true, "unknown": true} {
		r.Data["photo"] = Data{"origin": origin}
		if BookOnlyPhoto(r) != want {
			t.Errorf("%q", origin)
		}
	}
	r.Data["role"] = "receipt"
	if BookOnlyPhoto(r) {
		t.Fatal("receipt is not an illustration")
	}
}

func TestUndecidedExcludesOrdinaryAndChosenItems(t *testing.T) {
	id := NewID()
	d := Data{"type": "stay"}
	if Undecided(d) {
		t.Fatal("ordinary")
	}
	d["candidates"] = []any{Data{"id": id}, Data{"id": NewID()}}
	if !Undecided(d) {
		t.Fatal("no decision")
	}
	d["chosen_candidate_id"] = id
	if Undecided(d) {
		t.Fatal("chosen")
	}
}
