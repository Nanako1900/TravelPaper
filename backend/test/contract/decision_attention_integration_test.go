//go:build integration

package contract_test

import (
	"fmt"
	"testing"
	"time"
)

func TestDecisionAttentionFollowsChoiceCancellationAndDeadline(t *testing.T) {
	s, owner, book := openTrip(t)
	peer, _ := itineraryPeer(t, s, owner, book)
	day := time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)
	input := fmt.Sprintf(`{"date":%q,"type":"food","title":"雾川的午饭","decide_by":"2000-01-01","candidates":[{"name":"星原"},{"name":"团团"}]}`, day)
	slot := s.call(t, owner, "createItem", book, input, 201).body
	id := textField(t, slot, "id")
	alert := object{
		"kind": "decision_due", "subject": "雾川的午饭", "date": "2000-01-01", "actor_member_id": nil,
		"target": object{"type": "item", "book_id": book, "id": id},
	}
	wantAttention(t, s, owner, alert)
	wantAttention(t, s, peer, alert)
	filter := "?book_id=" + book
	wantFields(t, s.call(t, peer, "listAttention", filter, "", 200).body, object{"items": []any{alert}})
	wantProblem(t, s.call(t, s.login(t, "团团"), "listAttention", filter, "", 404), "not_found", nil)
	path := book + "/" + id
	choice := rowsOf(t, slot, "candidates", 2)[1]
	chosen := fmt.Sprintf(`{"candidate_id":%q}`, textField(t, choice, "id"))
	s.call(t, peer, "chooseCandidate", path, chosen, 200, "If-Match", `"1"`)
	wantAttention(t, s, owner)
	wantAttention(t, s, peer)
	s.call(t, owner, "cancelChoice", path, "", 200, "If-Match", `"2"`)
	wantAttention(t, s, peer, alert)
	cleared := s.call(t, peer, "patchItem", path, `{"decide_by":null}`, 200, "If-Match", `"3"`)
	wantAttention(t, s, owner)
	undo := s.call(t, owner, "revertChangeSet", book+"/"+cleared.header.Get("X-Change-Set"), "", 200)
	wantFields(t, rowsOf(t, undo.body, "results", 1)[0], object{"outcome": "reverted", "reason": nil})
	wantAttention(t, s, peer, alert)
}
