// Package signer authenticates the back-channel calls between the hub and its
// spokes with an HMAC-SHA256 signature over the request body. This keeps the
// spokes from trusting anything that merely reaches their logout endpoint.
package signer

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

// Header is the HTTP header carrying the hex-encoded signature.
const Header = "X-Logout-Signature"

// Sign returns the hex-encoded HMAC-SHA256 of body keyed by secret.
func Sign(secret, body []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// Verify reports whether sig is a valid signature for body under secret.
// The comparison is constant-time to avoid timing side channels.
func Verify(secret, body []byte, sig string) bool {
	want := Sign(secret, body)
	return hmac.Equal([]byte(want), []byte(sig))
}
