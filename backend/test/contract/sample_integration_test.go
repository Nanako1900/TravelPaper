//go:build integration

package contract_test

import (
	"crypto/rand"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/sample"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestSeededBookLoginClaimEditUndoAndRedo(t *testing.T) {
	s := devSite(t)
	accounts := session.New(s.pool, rand.Text()+rand.Text())
	now := time.Date(2026, 12, 31, 15, 0, 0, 0, time.UTC)
	made, err := sample.Seed(t.Context(), s.engine, accounts, now)
	testdb.Require(t, err)
	if !made {
		t.Fatal("missing example")
	}
	a, b := s.login(t, "阿树"), s.login(t, "小禾")
	list := s.call(t, a, "listBooks", "", "", 200)
	entry := rowsOf(t, list.body, "items", 1)[0]
	id := textField(t, entry, "id")
	wantFields(t, entry, object{"start_date": "2027-01-01", "end_date": "2027-01-05", "title": "示例之旅"})
	companion := rowsOf(t, s.call(t, b, "listBooks", "", "", 200).body, "items", 1)[0]
	wantFields(t, companion, object{"id": id})
	overview := s.call(t, a, "getBook", id, "", 200)
	wantFields(t, obj(t, overview.body["counts"]), object{"bookings_total": 5, "bookings_todo": 3, "inbox": 0})
	people := rowsOf(t, overview.body, "members", 3)
	for i, name := range []string{"阿树", "小禾", "团团"} {
		wantFields(t, people[i], object{"name": name, "claimed": i != 2})
	}
	wantFields(t, s.call(t, b, "getInvite", id, "", 200).body, object{"enabled": false, "url": nil})
	guest := textField(t, people[2], "id")
	first := checkSeedDays(t, s, a, id, guest, overview.body)
	c := s.login(t, "团团")
	rowsOf(t, s.call(t, c, "listBooks", "", "", 200).body, "items", 0)
	invite := openInvite(t, s, b, id)
	joined := s.call(t, c, "acceptInvite", invite, fmt.Sprintf(`{"member_id":%q}`, guest), 200)
	wantFields(t, joined.body, object{"book_id": id, "member_id": guest})
	view := s.call(t, c, "getBook", id, "", 200)
	wantFields(t, obj(t, view.body["book"]), object{"me": guest})
	same := checkSeedDays(t, s, c, id, guest, view.body)
	if !reflect.DeepEqual(same, first) {
		t.Fatal("member claim changed existing item")
	}
	exerciseSeedEdit(t, s, a, b, id, first)
	for _, value := range []string{a.token, b.token, c.token, c.csrf, invite, guest, "星原", "雾川", "阿树", "示例之旅"} {
		if strings.Contains(s.logs.String(), value) {
			t.Fatal("access log leaked example content or credentials")
		}
	}
}

func checkSeedDays(t *testing.T, s *site, a browser, id, guest string, overview object) object {
	t.Helper()
	var first object
	var stay string
	for i, day := range rowsOf(t, overview, "days", 5) {
		city := "雾川"
		if i >= 2 {
			city = "星原"
		}
		date := fmt.Sprintf("2027-01-%02d", i+1)
		wantFields(t, day, object{"item_count": 4, "date": date, "city": city, "version": 1, "drift": 0})
		r := s.call(t, a, "getDay", id+"/"+date, "", 200)
		if !reflect.DeepEqual(r.body["day"], day) {
			t.Fatal("day and overview disagree")
		}
		items := rowsOf(t, r.body, "items", 4)
		leg := rowsOf(t, r.body, "legs", 1)[0]
		wantFields(t, leg, object{"from_item_id": items[0]["id"], "to_item_id": items[1]["id"]})
		if i == 2 {
			wantFields(t, leg, object{"mode": "bus", "minutes": 35, "cost_per_person": true})
			wantMoney(t, leg, "cost", "JPY", 600)
			wantFields(t, obj(t, items[3]["estimate"]), object{"min": 42000, "max": 48000, "currency": "JPY"})
		} else {
			wantFields(t, leg, object{"mode": "walk", "minutes": 15, "cost": nil})
		}
		if textField(t, leg, "maps_url") == "" {
			t.Fatal("directions missing")
		}
		for j, kind := range []string{"exact", "range", "period", "none"} {
			wantFields(t, obj(t, items[j]["time"]), object{"kind": kind})
		}
		wantFields(t, items[2], object{"participant_ids": []any{guest}})
		if i == 0 {
			first = items[0]
		}
		if i == 2 {
			wantFields(t, obj(t, items[0]["transport"]), object{"from": "雾川", "to": "星原", "pax": 3})
		}
		if i == 0 || i == 2 {
			stay = textField(t, items[3], "id")
			wantFields(t, items[3], object{"type": "stay", "needs_booking": true})
		}
		if i < 4 {
			wantFields(t, day, object{"stay_item_id": stay})
		} else {
			wantFields(t, day, object{"stay_item_id": nil})
		}
	}
	return first
}

func exerciseSeedEdit(t *testing.T, s *site, a, b browser, id string, first object) {
	t.Helper()
	path := id + "/" + textField(t, first, "id")
	patched := s.call(t, a, "patchItem", path, `{"title":"星原"}`, 200, "If-Match", `"1"`)
	wantFields(t, patched.body, object{"version": 2, "title": "星原"})
	group := patched.header.Get("X-Change-Set")
	changes := s.call(t, b, "listChanges", id+"?limit=1", "", 200)
	latest := rowsOf(t, changes.body, "items", 1)[0]
	wantFields(t, latest, object{"id": group, "op_count": 1, "summary": nil})
	undo := s.call(t, b, "revertChangeSet", id+"/"+group, "", 200)
	wantFields(t, rowsOf(t, undo.body, "results", 1)[0], object{"reason": nil, "outcome": "reverted"})
	wantFields(t, s.call(t, a, "getItem", path, "", 200).body, object{"version": 3, "title": first["title"]})
	s.call(t, a, "revertChangeSet", id+"/"+undo.header.Get("X-Change-Set"), "", 200)
	wantFields(t, s.call(t, b, "getItem", path, "", 200).body, object{"version": 4, "title": "星原"})
}
