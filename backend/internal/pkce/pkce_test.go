package pkce

import (
	"strings"
	"testing"
)

func TestS256AppendixBAndBoundaries(t *testing.T) {
	const raw = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	const encoded = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	if !ValidVerifier(raw) || Challenge(raw) != encoded || !ValidChallenge(encoded) {
		t.Fatal("RFC 7636 Appendix B example rejected")
	}
	if !ValidVerifier(strings.Repeat("-_~.", 32)) || ValidVerifier(raw[:42]) ||
		ValidVerifier(strings.Repeat("a", 129)) || ValidVerifier(raw+"=") {
		t.Fatal("wrong verifier alphabet or length")
	}
	for _, bad := range []string{encoded + "=", encoded[:42], encoded[:42] + "N", encoded[:42] + "\n", "+" + encoded[1:]} {
		if ValidChallenge(bad) {
			t.Fatal("noncanonical S256 challenge accepted")
		}
	}
}
