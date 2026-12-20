package oauth

import (
	"crypto/rand"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestConsentRequiresSameSessionAndExactlyOneCSRFHeader(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*flow, *http.Request)
		status int
		code   string
	}{
		{"logged out", func(_ *flow, r *http.Request) { r.Header.Del("Cookie") }, 403, "access_denied"},
		{"bearer", func(_ *flow, r *http.Request) { r.Header.Set("Authorization", "Bearer "+rand.Text()) }, 403, "access_denied"},
		{"MCP actor", func(f *flow, _ *http.Request) { f.Actor.Via = core.MCP }, 403, "access_denied"},
		{"no proof", func(_ *flow, r *http.Request) { r.Header.Del("X-TP-CSRF") }, 403, "access_denied"},
		{"wrong proof", func(_ *flow, r *http.Request) { r.Header.Set("X-TP-CSRF", rand.Text()) }, 403, "access_denied"},
		{"duplicate proof", func(f *flow, r *http.Request) { r.Header.Add("X-TP-CSRF", f.csrf) }, 403, "access_denied"},
		{"new actor", func(f *flow, _ *http.Request) { f.Actor.UserID = core.NewID() }, 400, "invalid_request"},
		{"new session", func(f *flow, r *http.Request) {
			f.csrf, f.cookie = rand.Text(), sessionCookie()
			r.Header.Del("Cookie")
			r.AddCookie(f.cookie)
			r.Header.Set("X-TP-CSRF", f.csrf)
		}, 400, "invalid_request"},
		{"query", func(_ *flow, r *http.Request) { r.URL.RawQuery = "access=write" }, 400, "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setup()
			form := formFor(t, f.authorize(t))
			r := f.decision(t, form)
			tc.mutate(f, r)
			expectError(t, f.run(r), tc.status, tc.code)
			if f.store.saves != 0 {
				t.Fatal("consent accepted without authenticated browser and proof")
			}
		})
	}
}

func TestConsentRejectsTamperingAndDuplicates(t *testing.T) {
	for _, tc := range []struct{ field, value string }{
		{"client_id", core.NewID()}, {"redirect_uri", "https://other.example"},
		{"scope", "mcp offline_access"}, {"state", rand.Text()}, {"resource", "https://other.example"},
		{"user_id", core.NewID()}, {"code_challenge", rand.Text()}, {"request_id", rand.Text()},
		{"decision", ""}, {"decision", "other"}, {"access", "other"}, {"can_create_books", "on"}, {"hold_changes", "0"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			f := setup()
			form := formFor(t, f.authorize(t))
			form.Set(tc.field, tc.value)
			expectError(t, f.run(f.decision(t, form)), 400, "invalid_request")
			if f.store.saves != 0 {
				t.Fatal("accepted untrusted form values")
			}
		})
	}
	f := setup()
	form := formFor(t, f.authorize(t))
	form["access"] = []string{"read", "write"}
	expectError(t, f.run(f.decision(t, form)), 400, "invalid_request")
}

func TestConsentRejectsRegistrationCleanedUpWhileFormWasOpen(t *testing.T) {
	f := setup()
	form := formFor(t, f.authorize(t))
	f.store.fail = &core.Error{Code: core.Unauthenticated}
	expectError(t, f.run(f.decision(t, form)), 400, invalidRequest)
	if f.store.saves != 0 {
		t.Fatal("issued a code after the public registration expired")
	}
}

func TestConsentRequiresWriteToGrantBookCreation(t *testing.T) {
	for _, access := range []string{"read", ""} {
		f := setup()
		form := formFor(t, f.authorize(t))
		if access != "" {
			form.Set("access", access)
		}
		form.Set("can_create_books", "true")
		expectError(t, f.run(f.decision(t, form)), 400, "invalid_request")
		if f.store.saves != 0 {
			t.Fatal("read-only consent authorized book creation")
		}
		form.Set("access", "write")
		object(t, f.run(f.decision(t, form)), 200)
		if f.store.saves != 1 || !f.store.grant.Write || !f.store.grant.CanCreateBooks {
			t.Fatal("rejected choice could not be corrected")
		}
	}
}

func TestReadOnlyCreationDoesNotPreventDenial(t *testing.T) {
	f := setup()
	form := formFor(t, f.authorize(t))
	form.Set("decision", "deny")
	form.Set("access", "read")
	form.Set("can_create_books", "true")
	result := callbackQuery(t, f.run(f.decision(t, form)), callback+"&")
	if result.Get("error") != "access_denied" || result.Has("code") || f.store.saves != 0 {
		t.Fatal("denying consent should never issue a grant")
	}
}

func TestConsentChecksMembershipAndLiveBookAgainAtSubmit(t *testing.T) {
	for _, change := range []string{"unknown", "deleted", "departed", "unbound", "inactive"} {
		t.Run(change, func(t *testing.T) {
			f := setup()
			form := formFor(t, f.authorize(t))
			form.Set("book_ids", f.BookID)
			member := f.Image.Records[core.Key{Kind: "member", ID: f.Actor.MemberID}].Data
			switch change {
			case "unknown":
				form.Set("book_ids", core.NewID())
			case "deleted":
				now := time.Now()
				b := f.Image.Records[core.Key{Kind: "book", ID: f.BookID}]
				b.DeletedAt = &now
				f.Image.Records[b.Key] = b
			case "departed":
				member["_user_id"] = core.NewID()
			case "unbound":
				member["_user_id"] = nil
			case "inactive":
				member["status"] = "left"
			}
			expectError(t, f.run(f.decision(t, form)), 400, "invalid_request")
			if f.store.saves != 0 {
				t.Fatal("unavailable book was granted")
			}
		})
	}
}

func TestVerifyBooksBoundsAndOpaqueErrors(t *testing.T) {
	f := setup()
	ctx := t.Context()
	ids := []string{f.BookID}
	for range 100 {
		id, member := core.NewID(), core.NewID()
		b := f.Seed("book", id, core.Data{"title": "示例之旅"})
		m := f.Seed("member", member, core.Data{"status": "active", "_user_id": f.Actor.UserID})
		b.BookID, m.BookID = id, id
		f.Image.Records[b.Key], f.Image.Records[m.Key] = b, m
		ids = append(ids, id)
	}
	if f.server.VerifyBooks(ctx, f.Actor, nil) != nil || f.server.VerifyBooks(ctx, f.Actor, ids[:100]) != nil {
		t.Fatal("zero and one hundred accessible books must be selectable")
	}
	for _, bad := range [][]string{ids, {"bad"}, {f.BookID, f.BookID}, {core.NewID()}} {
		err := f.server.VerifyBooks(ctx, f.Actor, bad)
		d, ok := errors.AsType[*core.Error](err)
		if !ok || d.Code != core.InvalidRequest || !slices.Equal(d.Fields, []string{"book_ids"}) {
			t.Fatal("expected a single book_ids field error")
		}
	}
	other := core.Actor{UserID: core.NewID(), Via: core.Web, MemberID: f.Actor.MemberID}
	if err := f.server.VerifyBooks(ctx, other, ids[:1]); !domain(err, core.InvalidRequest) {
		t.Fatal("another account was able to reuse an active member ID")
	}
	if err := f.server.VerifyBooks(ctx, core.Actor{Via: core.MCP, UserID: f.Actor.UserID}, nil); !domain(err, core.HumanOnly) {
		t.Fatal("connection administration must be restricted to website users")
	}
	f.Failure = errors.New("storage offline")
	if err := f.server.VerifyBooks(ctx, f.Actor, ids[:1]); !errors.Is(err, f.Failure) {
		t.Fatal("storage failure hidden as a validation failure")
	}
}

func TestConsentDoesNotListDeletedOrForeignBook(t *testing.T) {
	f := setup()
	now := time.Now()
	b := f.Image.Records[core.Key{Kind: "book", ID: f.BookID}]
	b.DeletedAt = &now
	f.Image.Records[b.Key] = b
	foreignID := core.NewID()
	for _, rec := range []core.Record{
		f.Seed("book", foreignID, core.Data{"title": "雾川"}),
		f.Seed("member", core.NewID(), core.Data{"status": "active", "_user_id": core.NewID()}),
	} {
		rec.BookID = foreignID
		f.Image.Records[rec.Key] = rec
	}
	w := f.authorize(t)
	form := formFor(t, w)
	if strings.Contains(w.Body.String(), f.BookID) || strings.Contains(w.Body.String(), foreignID) ||
		strings.Contains(w.Body.String(), "雾川") || !strings.Contains(w.Body.String(), "暂时没有") {
		t.Fatal("deleted or other user's book was displayed")
	}
	form.Set("book_ids", foreignID)
	expectError(t, f.run(f.decision(t, form)), 400, "invalid_request")
}

func TestConsentPreservesAllSelectedBooks(t *testing.T) {
	f := setup()
	other := core.NewID()
	for _, rec := range []core.Record{
		f.Seed("book", other, core.Data{"title": "示例之旅"}),
		f.Seed("member", core.NewID(), core.Data{"status": "active", "_user_id": f.Actor.UserID}),
	} {
		rec.BookID = other
		f.Image.Records[rec.Key] = rec
	}
	form := formFor(t, f.authorize(t))
	form["book_ids"] = []string{f.BookID, other}
	object(t, f.run(f.decision(t, form)), 200)
	if !slices.Equal(f.store.grant.BookIDs, []string{f.BookID, other}) {
		t.Fatal("multi-select consent changed the selected book IDs")
	}
}

func TestAuthorizationServerFailuresRemainGeneric(t *testing.T) {
	f := setup()
	fail := errors.New(rand.Text())
	form := formFor(t, f.authorize(t))
	form.Set("book_ids", f.BookID)
	f.Failure = fail
	expectError(t, f.authorize(t), 500, "server_error")
	expectError(t, f.run(f.decision(t, form)), 500, "server_error")
	f.Failure = nil
	form = formFor(t, f.authorize(t))
	f.store.fail = fail
	expectError(t, f.run(f.decision(t, form)), 500, "server_error")
	expectError(t, f.authorize(t), 500, "server_error")
	expectError(t, f.register(t, metadata()), 500, "server_error")
	q := "client_id=" + f.store.client.ID + "&token=" + rand.Text()
	expectError(t, f.run(postRequest(t, "/oauth/revoke", formType, q)), 500, "server_error")
	f.store.fail = nil
	f.server.Session = func(*http.Request) (core.Actor, string, error) { return core.Actor{}, "", fail }
	expectError(t, f.authorize(t), 500, "server_error")
}
