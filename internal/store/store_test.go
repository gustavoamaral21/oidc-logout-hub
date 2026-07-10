package store

import (
	"testing"
	"time"
)

func TestRevokeAndExpiry(t *testing.T) {
	now := time.Unix(1_000, 0)
	clock := func() time.Time { return now }
	r := NewRevocations(30*time.Second, clock)

	if r.Revoked("user-1") {
		t.Fatal("subject revoked before any logout")
	}

	r.Revoke("user-1")
	if !r.Revoked("user-1") {
		t.Fatal("subject not revoked right after logout")
	}

	// advance past the TTL -> no longer revoked
	now = now.Add(31 * time.Second)
	if r.Revoked("user-1") {
		t.Fatal("subject still revoked after TTL elapsed")
	}
}

func TestRevokeIsPerSubject(t *testing.T) {
	r := NewRevocations(time.Minute, nil)
	r.Revoke("a")
	if !r.Revoked("a") {
		t.Fatal("a should be revoked")
	}
	if r.Revoked("b") {
		t.Fatal("b should not be revoked")
	}
}
