// Package auth signs the operator in to Slack with OAuth and PKCE, so no
// credential has to be copied by hand (ADR 159).
//
// A Slack app created from slack-app-manifest.signin*.yaml has PKCE on and
// a localhost redirect. Slack then treats it as a public client: the code
// is exchanged without a client secret, user scopes only, and tokens
// rotate (12-hour access token, refresh token valid 30 days). The only
// value the operator supplies is the app's Client ID, which is public.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// newVerifier returns a PKCE code verifier: 32 random bytes, base64url
// without padding (43 characters, inside RFC 7636's 43–128 range).
func newVerifier() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// challenge is the S256 code challenge for a verifier, the only method
// Slack supports.
func challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
