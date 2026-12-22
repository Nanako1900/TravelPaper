package session

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io/fs"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestTemporaryLoginDataIsBoundToBothHashesAndField(t *testing.T) {
	s := New(nil, rand.Text()+rand.Text())
	original := account.Attempt{StateHash: sha256.Sum256([]byte(rand.Text())), BrowserHash: sha256.Sum256([]byte(rand.Text())), Verifier: rand.Text(), ReturnTo: "/join/sample/claim"}
	protected := original
	if err := s.protect(&protected, true); err != nil || protected.Verifier == original.Verifier || protected.ReturnTo == original.ReturnTo {
		t.Fatal("plaintext login data")
	}
	another := original
	if err := s.protect(&another, true); err != nil || another.Verifier == protected.Verifier || another.ReturnTo == protected.ReturnTo {
		t.Fatal("reused login ciphertext")
	}
	for name, change := range map[string]func(*account.Attempt){
		"other state":    func(a *account.Attempt) { a.StateHash[0]++ },
		"other browser":  func(a *account.Attempt) { a.BrowserHash[0]++ },
		"swapped fields": func(a *account.Attempt) { a.ReturnTo = a.Verifier },
		"truncated":      func(a *account.Attempt) { a.Verifier = "AQ" },
		"malformed":      func(a *account.Attempt) { a.ReturnTo = "!" },
	} {
		t.Run(name, func(t *testing.T) {
			invalid := protected
			change(&invalid)
			if err := s.protect(&invalid, false); err == nil {
				t.Fatal("accepted altered attempt")
			}
		})
	}
	if err := s.protect(&protected, false); err != nil || original != protected {
		t.Fatal("login data not restored")
	}
}

func TestAppLoginCannotMixOrImpersonateWebDestinations(t *testing.T) {
	s := New(nil, rand.Text())
	app := account.AppRequest{Client: "ios", Challenge: core.RandomToken(), RedirectURI: "org.example.app:/login/callback", State: rand.Text()}
	a := account.Attempt{StateHash: sha256.Sum256([]byte(rand.Text())), BrowserHash: sha256.Sum256([]byte(rand.Text())),
		Verifier: core.RandomToken(), App: &app}
	mixed := a
	mixed.ReturnTo = "/"
	if err := s.protect(&mixed, true); !errors.Is(err, fs.ErrInvalid) {
		t.Fatal("ambiguous login destination accepted")
	}
	data, marshalErr := json.Marshal(app)
	if marshalErr != nil {
		t.Fatal("could not construct app request")
	}
	b := account.Attempt{StateHash: sha256.Sum256([]byte(rand.Text())), BrowserHash: a.BrowserHash,
		Verifier: core.RandomToken(), ReturnTo: "/"}
	disguised := b
	disguised.ReturnTo = string(data)
	if err := s.protect(&disguised, true); !errors.Is(err, fs.ErrInvalid) {
		t.Fatal("web destination accepted an app request")
	}
	if err := s.protect(&a, true); err != nil || a.App != nil || a.ReturnTo == "" {
		t.Fatal("app request not replaced by protected data")
	}
	if err := s.protect(&b, true); err != nil {
		t.Fatal("failed to protect web attempt")
	}
	b.ReturnTo = a.ReturnTo
	if err := s.protect(&b, false); err == nil || b.App != nil {
		t.Fatal("app destination transplanted to another login state")
	}
}
