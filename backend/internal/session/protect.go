package session

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io/fs"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
)

// Existing browser destinations always start with '/'. Store the App's
// JSON object in the same encrypted field so it never becomes a web path.
func (s Reader) protect(a *account.Attempt, seal bool) error {
	if seal && a.App != nil {
		if a.ReturnTo != "" {
			return fs.ErrInvalid
		}
		data, err := json.Marshal(a.App)
		if err != nil {
			return err
		}
		a.ReturnTo, a.App = string(data), nil
	} else if seal && !strings.HasPrefix(a.ReturnTo, "/") {
		return fs.ErrInvalid
	}
	if err := s.protectFields(a, seal); err != nil {
		return err
	}
	if !seal && strings.HasPrefix(a.ReturnTo, "{") {
		var app account.AppRequest
		if err := json.Unmarshal([]byte(a.ReturnTo), &app); err != nil {
			return err
		}
		a.App, a.ReturnTo = &app, ""
	}
	return nil
}

// Bind both temporary fields to the state and browser with a per-attempt key.
func (s Reader) protectFields(a *account.Attempt, seal bool) error {
	key := hmac.New(sha256.New, []byte(s.secret))
	key.Write([]byte("travelpaper/login/v1\x00"))
	key.Write(a.StateHash[:])
	key.Write(a.BrowserHash[:])
	block, err := aes.NewCipher(key.Sum(nil))
	if err != nil {
		return err
	}
	box, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	for i, ptr := range []*string{&a.Verifier, &a.ReturnTo} {
		ad := []byte{byte(i)}
		if seal {
			nonce := make([]byte, box.NonceSize())
			rand.Read(nonce)
			*ptr = base64.RawURLEncoding.EncodeToString(box.Seal(nonce, nonce, []byte(*ptr), ad))
			continue
		}
		data, decodeErr := base64.RawURLEncoding.DecodeString(*ptr)
		if decodeErr != nil {
			return decodeErr
		}
		if len(data) < box.NonceSize()+box.Overhead() {
			return fs.ErrInvalid
		}
		plain, openErr := box.Open(nil, data[:box.NonceSize()], data[box.NonceSize():], ad)
		if openErr != nil {
			return openErr
		}
		*ptr = string(plain)
	}
	return nil
}
