package session

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestAppTokenRejectsNoncanonicalValuesBeforeLookup(t *testing.T) {
	raw := core.RandomToken()
	token := account.AppTokenPrefix + raw
	if !validAppToken(token) || validCookieToken(token) {
		t.Fatal("app token must select only the native store")
	}
	for _, invalid := range []string{
		"", raw, token[:len(token)-1], token + "=", token[:len(token)-1] + "B",
		account.AppTokenPrefix + "\n" + raw[1:], strings.ToUpper(account.AppTokenPrefix) + raw,
	} {
		principal, err := (Reader{}).ResolveApp(t.Context(), invalid)
		if denial, ok := errors.AsType[*core.Error](err); !ok || denial.Code != core.Unauthenticated || principal.User.ID != "" {
			t.Fatal("resolved invalid app token")
		}
		err = (Reader{}).LogoutApp(t.Context(), invalid, rand.Text())
		if denial, ok := errors.AsType[*core.Error](err); !ok || denial.Code != core.Unauthenticated {
			t.Fatal("logged out with invalid app token")
		}
	}
}

func TestSessionHashSeparatesCredentialAndTransport(t *testing.T) {
	raw := core.RandomToken()
	cookie, app := sessionHash("cookie", raw), sessionHash("app", raw)
	lookup := sha256.Sum256([]byte(raw))
	csrf := sha256.Sum256([]byte(CSRF(rand.Text(), raw)))
	if cookie == app || cookie == lookup || app == lookup || cookie == csrf || app == csrf {
		t.Fatal("download binding reused a credential digest or crossed transports")
	}
}
