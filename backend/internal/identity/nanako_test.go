package identity_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/identity"
)

func TestNanakoRejectsUnusableAuthorizationURLs(t *testing.T) {
	for _, base := range []string{"", "ftp://example.org", "https://" + strings.Repeat("a", 2040)} {
		provider := identity.NewNanako(base, clientID, "", publicURL)
		location, err := provider.Start("state", "challenge")
		step, ok := errors.AsType[*diagnostic.StepError](err)
		if !ok || step.Module != "identity" || step.Step != "build authorization URL" || location != "" {
			t.Fatal("unusable authorization URL should fail before browser navigation")
		}
	}
}

func TestNanakoRequiresBothCodeAndVerifier(t *testing.T) {
	l := standard(t)
	for _, tc := range []struct{ code, verifier string }{
		{"", strings.Repeat("a", 43)}, {l.code, ""}, {l.code, strings.Repeat("a", 129)},
	} {
		got, err := l.flow.Provider.Identify(t.Context(), tc.code, tc.verifier)
		wantError(t, err, core.Error{Code: core.Unauthenticated})
		if got != (account.Profile{}) || len(l.calls()) != 0 {
			t.Fatal("missing code or invalid verifier reached the token endpoint")
		}
	}
}

func TestNanakoExchangeAndProfileCreateOnlyALocalSession(t *testing.T) {
	l := standard(t)
	const path = "/join/sample-invite-token?from=%2Fbooks&view=cover"
	q, browser := l.begin(t, path)
	location, cookie, err := l.flow.Callback(t.Context(), q, browser)
	if err != nil || location != path || cookie != "mock-local-cookie" {
		t.Fatal("successful callback lost the return path or local session")
	}
	calls := l.calls()
	if len(calls) != 2 {
		t.Fatalf("expected one exchange and one profile request, got %d calls", len(calls))
	}
	post := calls[0]
	if post.method != "POST" || post.uri != "/oauth/token" || post.auth != "" || post.media != "application/x-www-form-urlencoded" {
		t.Fatal("expected a form POST without HTTP authorization or URL credentials")
	}
	form, err := url.ParseQuery(post.body)
	want := url.Values{
		"grant_type": {"authorization_code"}, "code": {l.code}, "code_verifier": {l.store.attempt.Verifier},
		"client_id": {clientID}, "client_secret": {l.secret}, "redirect_uri": {callback},
	}
	if err != nil || !reflect.DeepEqual(form, want) || !strings.Contains(post.body, url.QueryEscape(l.secret)) ||
		!strings.Contains(post.body, url.QueryEscape(l.code)) {
		t.Fatal("wrong OAuth form fields, PKCE verifier, callback or padding encoding")
	}
	if calls[1] != (request{method: "GET", uri: "/oauth/userinfo", auth: "Bearer mock-access="}) {
		t.Fatal("access token must travel only in the userinfo authorization header")
	}
	picture := "https://cdn.example.org/avatar"
	profile := account.Profile{Provider: "nanako", Subject: "0195f000-0000-7000-8000-000000009001", Name: "阿树", Picture: &picture}
	if !reflect.DeepEqual(l.store.profile, profile) || l.store.issues != 1 || l.store.key != "" || l.store.previous != "" {
		t.Fatal("session issuance must receive exactly the verified profile and no replay credentials")
	}
}

func TestNanakoKeepsOpaqueSubjectsAndNormalizesAbsentPictures(t *testing.T) {
	for _, tc := range []struct{ name, user, sub, display string }{
		{"numeric string", `{"sub":"00042","name":"小禾","picture":""}`, "00042", "小禾"},
		{"legacy number", `{"sub":9007199254740993,"name":"团团"}`, "9007199254740993", "团团"},
		{"opaque subject", `{"sub":"sample-sub","name":" 阿树 "}`, "sample-sub", " 阿树 "},
		{"explicit fallback text", `{"sub":"sample-sub","name":"同行人"}`, "sample-sub", "同行人"},
		{"maximum display", `{"sub":"42","name":"` + strings.Repeat("小禾", 60) + `"}`, "42", strings.Repeat("小禾", 60)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLogin(t, reply{200, goodToken}, reply{200, tc.user})
			q, browser := l.begin(t, "/")
			_, _, err := l.flow.Callback(t.Context(), q, browser)
			want := account.Profile{Provider: "nanako", Subject: tc.sub, Name: tc.display}
			if err != nil || l.store.profile != want {
				t.Fatal("profile lost an opaque subject, modified the display name or retained an empty avatar")
			}
		})
	}
}

func TestNanakoMissingNameUsesFixedLabelWithoutExposingSubject(t *testing.T) {
	for _, value := range []string{"", `,"name":null`, `,"name":""`, `,"name":" 　"`} {
		user := `{"sub":"sample-sub"` + value + `,"picture":"https://cdn.example.org/avatar"}`
		l := newLogin(t, reply{200, goodToken}, reply{200, user})
		q, browser := l.begin(t, "/")
		path, cookie, err := l.flow.Callback(t.Context(), q, browser)
		p := l.store.profile
		if err != nil || path != "/" || cookie != "mock-local-cookie" || l.store.issues != 1 ||
			!p.NameIsFallback || p.Name != "同行人" || p.Subject != "sample-sub" || p.Picture == nil || *p.Picture != "https://cdn.example.org/avatar" {
			t.Error("expected a local session with a stable fallback label, separate subject and original picture")
		}
	}
}

func TestNanakoAcceptsOmittedScopeGrantedProfileAndBearerCase(t *testing.T) {
	for name, token := range map[string]string{
		"absent scope": strings.Replace(goodToken, `,"scope":"profile"`, "", 1),
		"first scope":  strings.Replace(goodToken, "profile", "profile email", 1),
		"last scope":   strings.Replace(goodToken, "profile", "email profile", 1),
		"middle scope": strings.Replace(goodToken, "profile", "email profile phone", 1),
		"case":         strings.Replace(goodToken, "Bearer", "bEaReR", 1),
	} {
		t.Run(name, func(t *testing.T) {
			l := newLogin(t, reply{200, token}, reply{200, goodUser})
			q, browser := l.begin(t, "/")
			path, cookie, err := l.flow.Callback(t.Context(), q, browser)
			if err != nil || path != "/" || cookie != "mock-local-cookie" || l.store.issues != 1 || l.store.profile.Name != "阿树" {
				t.Fatal("valid token response did not complete login")
			}
			if calls := l.calls(); len(calls) != 2 || calls[1].auth != "Bearer mock-access=" {
				t.Fatal("did not use the access token once as Bearer")
			}
		})
	}
}

// Every failed exchange is followed by the same callback again. Only one
// request may reach the token endpoint, even for redirects and server errors.
func expectUpstreamFailure(t *testing.T, token, user reply, total int) {
	t.Helper()
	l := newLogin(t, token, user)
	q, browser := l.begin(t, "/")
	l.reject(t, q, browser)
	l.reject(t, q, browser)
	calls := l.calls()
	if l.store.pending || l.store.issues != 0 || len(calls) != total || calls[0].uri != "/oauth/token" ||
		total == 2 && calls[1].uri != "/oauth/userinfo" {
		t.Fatal("upstream failure left a reusable attempt, issued a session, retried or followed a redirect")
	}
}

func TestRejectedTokenResponses(t *testing.T) {
	change := func(from, to string) reply { return reply{200, strings.Replace(goodToken, from, to, 1)} }
	for name, failure := range map[string]reply{
		"denied":             {400, goodToken},
		"unavailable":        {503, goodToken},
		"redirect":           {302, goodToken},
		"repost":             {307, goodToken},
		"missing access":     change("access_token", "id_token"),
		"empty access":       change("mock-access=", ""),
		"header newline":     change("mock-access=", `mock\r\n`),
		"oversized access":   change("mock-access=", strings.Repeat("a", 4097)),
		"wrong token type":   change("Bearer", "Basic"),
		"missing type":       change("token_type", "type"),
		"null scope":         change(`"profile"`, "null"),
		"wrong type scope":   change(`"profile"`, `["profile"]`),
		"empty scope":        change("profile", ""),
		"malformed type":     change(`"Bearer"`, `["Bearer"]`),
		"insufficient scope": change("profile", "openid"),
		"substring scope":    change("profile", "extended_profile"),
		"comma delimited":    change("profile", "profile,email"),
		"tab delimited":      change("profile", `profile\temail`),
		"case matters":       change("profile", "PROFILE"),
		"error claim":        change("{", `{"error":"invalid_grant",`),
		"duplicate access":   change("{", `{"access_token":"other",`),
		"non-object JSON":    {200, "[" + goodToken + "]"},
		"invalid JSON":       {200, goodToken[:len(goodToken)-1]},
		"trailing JSON":      {200, goodToken + "{}"},
		"oversized body":     {200, goodToken + strings.Repeat(" ", (64<<10)-len(goodToken)+1)},
	} {
		t.Run(name, func(t *testing.T) { expectUpstreamFailure(t, failure, reply{200, goodUser}, 1) })
	}
}

func TestRejectedProfileResponses(t *testing.T) {
	change := func(from, to string) reply { return reply{200, strings.Replace(goodUser, from, to, 1)} }
	const subject = `"0195f000-0000-7000-8000-000000009001"`
	for name, failure := range map[string]reply{
		"revoked":                {401, goodUser},
		"redirect":               {302, goodUser},
		"temporary redirect":     {307, goodUser},
		"malformed JSON":         {200, "{"},
		"trailing JSON":          {200, goodUser + "{}"},
		"oversized body":         {200, goodUser + strings.Repeat(" ", 64<<10)},
		"missing subject":        change("sub", "id"),
		"case insensitive claim": change("sub", "SUB"),
		"duplicate subject":      change("{", `{"sub":"other",`),
		"empty subject":          change(subject, `""`),
		"oversized subject":      change(subject, `"`+strings.Repeat("a", 513)+`"`),
		"control in subject":     change(subject, `"42\u0000"`),
		"bad surrogate":          change(subject, `"\ud800"`),
		"fractional subject":     change(subject, "42.5"),
		"negative subject":       change(subject, "-42"),
		"boolean subject":        change(subject, "true"),
		"wrong name type":        change(`"阿树"`, "true"),
		"duplicate name":         change("{", `{"name":"",`),
		"long name":              change("阿树", strings.Repeat("小禾", 60)+"团"),
		"zero in name":           change("阿树", `阿\u0000树`),
		"invalid UTF-8":          change("阿树", "\xff"),
		"object picture":         change(`"https://cdn.example.org/avatar"`, "{}"),
		"unsafe picture":         change("https://cdn.example.org/avatar", "data:text/plain,sample"),
		"relative picture":       change("https://cdn.example.org/avatar", "//cdn.example.org/avatar"),
		"missing picture host":   change("cdn.example.org", ""),
		"embedded credentials":   change("cdn.example.org", "example@cdn.example.org"),
		"long picture":           change("avatar", strings.Repeat("a", 2048)),
		"picture whitespace":     change("avatar", "a b"),
		"bad query escape":       change("avatar", "avatar?x=%zz"),
	} {
		t.Run(name, func(t *testing.T) { expectUpstreamFailure(t, reply{200, goodToken}, failure, 2) })
	}
}

func TestCanceledExchangePreservesDiagnosticCause(t *testing.T) {
	l := standard(t)
	q, browser := l.begin(t, "/")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	location, cookie, err := l.flow.Callback(ctx, q, browser)
	if !errors.Is(err, context.Canceled) || location != "" || cookie != "" || len(l.calls()) != 0 {
		t.Fatal("canceled exchange continued or lost its cause")
	}
	var logs bytes.Buffer
	diagnostic.Failure(diagnostic.New(&logs, slog.LevelInfo, "", ""), "handle request", err)
	for _, value := range []string{`"module":"identity"`, `"exchange authorization code"`, `"reason":"canceled"`} {
		if !strings.Contains(logs.String(), value) {
			t.Fatal("missing diagnostic step or canceled reason")
		}
	}
}

func TestNoProviderCredentialsInLogsErrorsOrSessionState(t *testing.T) {
	var logs bytes.Buffer
	logger := diagnostic.New(&logs, slog.LevelInfo, "", "")
	prior := slog.Default()
	slog.SetDefault(logger)
	defer slog.SetDefault(prior)
	for _, status := range []int{200, 401} {
		user := reply{status, goodUser}
		if status == 401 {
			user.body = `{"error":"invalid_token","error_description":"private-provider-detail"}`
		}
		l := newLogin(t, reply{200, goodToken}, user)
		q, browser := l.begin(t, "/")
		location, cookie, err := l.flow.Callback(t.Context(), q, browser)
		if status == 401 {
			wantError(t, err, core.Error{Code: core.Unauthenticated})
			diagnostic.Failure(logger, "handle request", err)
		} else if err != nil {
			t.Fatal("expected successful exchange")
		}
		out := location + cookie + logs.String() + fmt.Sprintf("%+v", l.store)
		provider := fmt.Sprintf("%#v", l.flow.Provider)
		if strings.Contains(provider, "mock-access=") || strings.Contains(provider, "mock-refresh=") ||
			strings.Contains(logs.String(), l.store.attempt.Verifier) || strings.Contains(logs.String(), "mock-local-cookie") {
			t.Fatal("provider retained tokens or logged private login state")
		}
		for cause := err; cause != nil; cause = errors.Unwrap(cause) {
			out += cause.Error()
		}
		for _, value := range []string{l.secret, l.code, "mock-access=", "mock-refresh=", "private-provider-detail", q.Get("state"), browser} {
			if strings.Contains(out, value) {
				t.Fatal("private credentials escaped the provider")
			}
		}
	}
}
