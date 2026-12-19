//go:build integration

package contract_test

import (
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func TestLoginPictureFollowsAccountWithoutChangingMemberNameOrHistory(t *testing.T) {
	s := devSite(t)
	user := s.login(t, "阿树")
	var ids []string
	for range 2 {
		created := s.call(t, user, "createBook", "", exampleBook, 201)
		id, _ := created.body["id"].(string)
		ids = append(ids, id)
	}
	sessions := session.New(s.pool, rand.Text()+rand.Text())
	updated := "https://example.org/avatar"
	for _, avatar := range []*string{&updated, nil} {
		token, err := sessions.Issue(t.Context(), account.Profile{Provider: "dev", Subject: "阿树", Name: "小禾", Picture: avatar}, "", "")
		testdb.Require(t, err)
		actor := browser{token: token}
		me := s.call(t, actor, "getMe", "", "", 200)
		var want any
		if avatar != nil {
			want = *avatar
		}
		if me.body["avatar_url"] != want || me.body["display_name"] != "小禾" {
			t.Fatal("stale account")
		}
		for _, id := range ids {
			overview := s.call(t, actor, "getBook", id, "", 200)
			people, ok := overview.body["members"].([]any)
			if !ok || len(people) != 1 {
				t.Fatal("missing member")
			}
			m := obj(t, people[0])
			if m["name"] != "阿树" || m["avatar_url"] != want || m["version"] != float64(1) {
				t.Fatal("stale member picture or changed name/version")
			}
		}
	}
	var groups int
	testdb.Require(t, s.pool.QueryRow(t.Context(), "SELECT count(*) FROM tp_change_sets").Scan(&groups))
	if groups != 2 {
		t.Fatal("login wrote to book")
	}
}

func TestLoginFailureShowsStepsWithoutSessionOrInput(t *testing.T) {
	s := devSite(t)
	c := s.login(t, "阿树")
	_, err := s.pool.Exec(t.Context(), "ALTER TABLE tp_users RENAME TO tp_unavailable_users")
	testdb.Require(t, err)
	failed := s.call(t, c, "devLogin", "", `{"name":"小禾"}`, 500)
	if failed.header.Get("Set-Cookie") != "" {
		t.Fatal("failed login returned a cookie")
	}
	logs := s.logs.String()
	for _, secret := range []string{c.csrf, c.token, "小禾", "阿树"} {
		if strings.Contains(logs, secret) {
			t.Fatal("private data in failure log")
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(logs), "\n") {
		var fields object
		if err = json.Unmarshal([]byte(line), &fields); err != nil {
			t.Fatal(err)
		}
		if fields["level"] != "ERROR" {
			continue
		}
		if fields["request_id"] != failed.header.Get("X-Request-ID") || fields["sqlstate"] != "42P01" || !strings.Contains(line, `"modules":["identity","session"]`) || !strings.Contains(line, `"steps":["issue local session","save account"]`) {
			t.Fatal("unhelpful login failure")
		}
		t.Log(line)
		return
	}
	t.Fatal("no failure log")
}
