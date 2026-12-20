package session

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"io/fs"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
)

// A return path may carry an invitation. Protect both temporary fields
// with a per-attempt key so neither can be moved to another browser or state.
func (s Reader) protect(a *account.Attempt, seal bool) error {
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
