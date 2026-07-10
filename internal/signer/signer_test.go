package signer

import "testing"

func TestSignVerifyRoundTrip(t *testing.T) {
	secret := []byte("s3cr3t")
	body := []byte(`{"subject":"user-1"}`)

	sig := Sign(secret, body)
	if sig == "" {
		t.Fatal("empty signature")
	}
	if !Verify(secret, body, sig) {
		t.Fatal("valid signature did not verify")
	}
}

func TestVerifyRejectsTampering(t *testing.T) {
	secret := []byte("s3cr3t")
	body := []byte(`{"subject":"user-1"}`)
	sig := Sign(secret, body)

	if Verify(secret, []byte(`{"subject":"attacker"}`), sig) {
		t.Fatal("accepted signature for tampered body")
	}
	if Verify([]byte("wrong-secret"), body, sig) {
		t.Fatal("accepted signature under the wrong secret")
	}
	if Verify(secret, body, "deadbeef") {
		t.Fatal("accepted a bogus signature")
	}
}
