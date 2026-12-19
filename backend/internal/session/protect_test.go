package session

import (
	"crypto/rand"
	"crypto/sha256"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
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
