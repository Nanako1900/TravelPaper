//go:build integration

package contract_test

import (
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestMemberNameComparisonAcrossBookCreationJoinRenameAndRestore(t *testing.T) {
	s := devSite(t)
	owner, peer := s.login(t, "阿树"), s.login(t, "小禾")
	prefix := strings.TrimSuffix(exampleBook, "}") + `,"member_names":`
	wantRule(t, s.call(t, owner, "createBook", "", prefix+`["团\u034f团","团团"]}`, 422), "member_name_taken")
	book := s.call(t, owner, "createBook", "", prefix+`["阿\u200c树","小\u2060禾","小禾\ufeff·2"]}`, 201)
	id := textField(t, book.body, "id")
	s.call(t, peer, "acceptInvite", openInvite(t, s, owner, id), "{}", 201)
	rows := rowsOf(t, s.call(t, peer, "listMembers", id, "", 200).body, "items", 5)
	for i, name := range []string{"阿树·2", "阿\u200c树", "小\u2060禾", "小禾\ufeff·2", "小禾·3"} {
		wantFields(t, rows[i], object{"name": name, "claimed": i == 0 || i == 4})
	}
	wantRule(t, s.call(t, owner, "createMember", id, `{"name":"阿树"}`, 422), "member_name_taken")
	path := id + "/" + textField(t, rows[1], "id")
	wantRule(t, s.call(t, peer, "patchMember", path, `{"name":"小\u200c禾"}`, 422, "If-Match", `"1"`), "member_name_taken")
	removed := s.call(t, peer, "requestMemberRemoval", path, "", 200, "If-Match", `"1"`)
	replacement := s.call(t, owner, "createMember", id, `{"name":"阿树"}`, 201)
	undo := s.call(t, peer, "revertChangeSet", id+"/"+removed.header.Get("X-Change-Set"), "", 200)
	wantFields(t, rowsOf(t, undo.body, "results", 1)[0], object{"outcome": "skipped", "reason": "changed_since"})
	all := rowsOf(t, s.call(t, owner, "listMembers", id, "", 200).body, "items", 6)
	wantFields(t, all[1], removed.body)
	wantFields(t, all[5], replacement.body)
	rowsOf(t, s.call(t, owner, "listBooks", "", "", 200).body, "items", 1)
}

func TestConcurrentMemberNameVariantsOnlyReserveOneActiveName(t *testing.T) {
	s, owner, book, _ := newItinerary(t)
	peer, _ := itineraryPeer(t, s, owner, book)
	start := make(chan struct{})
	var wg sync.WaitGroup
	names := []string{"团团", "团\u200c团"}
	replies := []*httptest.ResponseRecorder{httptest.NewRecorder(), httptest.NewRecorder()}
	for i, who := range []browser{owner, peer} {
		req := s.request(t, who, "createMember", book, `{"name":"`+names[i]+`"}`)
		wg.Go(func() {
			<-start
			s.handler.ServeHTTP(replies[i], req)
		})
	}
	close(start)
	wg.Wait()
	success := 0
	if replies[1].Code == 201 {
		success = 1
	}
	created := s.check(t, "createMember", replies[success], 201)
	wantFields(t, created.body, object{"name": names[success]})
	wantRule(t, s.check(t, "createMember", replies[1-success], 422), "member_name_taken")
	rows := rowsOf(t, s.call(t, peer, "listMembers", book, "", 200).body, "items", 3)
	wantFields(t, rows[2], created.body)
}
