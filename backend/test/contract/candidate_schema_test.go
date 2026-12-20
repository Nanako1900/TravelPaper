package contract_test

import "testing"

func TestB7CandidateInputValidatesDetailsOnTheCandidate(t *testing.T) {
	d := load(t)
	stay := object{"name": "阿树", "stay": object{"check_in_date": "2026-12-01", "check_out_date": "2026-12-02", "room": "小禾"}}
	ride := object{"name": "团团", "transport": object{"pax": 1, "from": "雾川", "to": "星原", "service": "团团"}}
	for typ, first := range map[string]object{"stay": stay, "transport": ride} {
		opts := []any{first, object{"name": "小禾", "stay": nil, "transport": nil}}
		d.check(t, schemas+"ItemCreate", object{"type": typ, "title": "雾川", "date": "2026-12-01", "candidates": opts})
		d.check(t, schemas+"ItemPatch", object{"candidates": opts})
		d.check(t, schemas+"CandidateCreate", first)
		d.reject(t, schemas+"CandidateCreate", object{"name": "小禾", typ: object{}}, "/"+typ, "anyOf")
	}
	d.check(t, schemas+"CandidatePatch", object{"stay": object{"room": "小禾"}, "transport": nil})
	d.reject(t, schemas+"CandidatePatch", object{}, "", "minProperties")
	for _, key := range []string{"id", "favorite", "votes", "photo_ids", "chosen_candidate_id", "ref"} {
		d.reject(t, schemas+"CandidateCreate", object{"name": "雾川", key: nil}, "", "additionalProperties")
	}
	for _, n := range []int{1, 7} {
		items := make([]any, n)
		for i := range items {
			items[i] = object{"name": "阿树"}
		}
		keyword := map[int]string{1: "minItems", 7: "maxItems"}[n]
		d.reject(t, schemas+"ItemPatch", object{"candidates": items}, "/candidates", keyword)
	}
}
