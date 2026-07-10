// Package store keeps track of recently revoked subjects so that applications
// can also *pull* the state (defence in depth) in case a pushed back-channel
// logout was missed. The default implementation is in-memory with a TTL.
package store

import (
	"sync"
	"time"
)

// Clock returns the current time; injectable so tests are deterministic.
type Clock func() time.Time

// Revocations tracks subjects that have been logged out until a TTL elapses.
type Revocations struct {
	mu  sync.Mutex
	now Clock
	ttl time.Duration
	m   map[string]time.Time // subject -> expiry
}

// NewRevocations creates a store where revocations last for ttl. If clock is
// nil, time.Now is used.
func NewRevocations(ttl time.Duration, clock Clock) *Revocations {
	if clock == nil {
		clock = time.Now
	}
	return &Revocations{now: clock, ttl: ttl, m: make(map[string]time.Time)}
}

// Revoke marks subject as logged out for the configured TTL.
func (r *Revocations) Revoke(subject string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.m[subject] = r.now().Add(r.ttl)
}

// Revoked reports whether subject is currently revoked, cleaning up expired
// entries lazily.
func (r *Revocations) Revoked(subject string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	exp, ok := r.m[subject]
	if !ok {
		return false
	}
	if !r.now().Before(exp) {
		delete(r.m, subject)
		return false
	}
	return true
}
