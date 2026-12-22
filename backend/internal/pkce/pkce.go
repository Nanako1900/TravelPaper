// Package pkce implements the S256 profile shared by native login and OAuth.
package pkce

import (
	"crypto/sha256"
	"encoding/base64"
	"regexp"
)

var verifier = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)

// ValidVerifier checks the unreserved ASCII alphabet and RFC 7636 §4.1 length.
func ValidVerifier(raw string) bool { return verifier.MatchString(raw) }

// Challenge returns BASE64URL(SHA256(ASCII(verifier))) without padding.
func Challenge(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// ValidChallenge rejects padding, line breaks and non-canonical trailing bits.
func ValidChallenge(value string) bool {
	if len(value) != 43 {
		return false
	}
	b, err := base64.RawURLEncoding.Strict().DecodeString(value)
	return err == nil && len(b) == sha256.Size
}
