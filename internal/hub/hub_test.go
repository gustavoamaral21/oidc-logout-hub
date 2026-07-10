package hub_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gustavoamaral21/oidc-logout-hub/internal/hub"
	"github.com/gustavoamaral21/oidc-logout-hub/internal/signer"
	"github.com/gustavoamaral21/oidc-logout-hub/internal/store"
)

const secret = "test-secret"

// fakeSpoke is a spoke that verifies the signature and records the subject it
// was asked to log out.
func fakeSpoke(t *testing.T, got *atomic.Value) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !signer.Verify([]byte(secret), body, r.Header.Get(signer.Header)) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		got.Store(string(body))
		w.WriteHeader(http.StatusNoContent)
	}))
}

func TestLogoutFansOutToAllSpokes(t *testing.T) {
	var a, b atomic.Value
	sa := fakeSpoke(t, &a)
	sb := fakeSpoke(t, &b)
	defer sa.Close()
	defer sb.Close()

	revs := store.NewRevocations(time.Minute, nil)
	h := hub.New([]hub.Spoke{
		{Name: "app-a", URL: sa.URL},
		{Name: "app-b", URL: sb.URL},
	}, revs, []byte(secret))

	results := h.Logout(context.Background(), "user-42", "user_request")
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2", len(results))
	}
	for _, r := range results {
		if !r.OK {
			t.Fatalf("spoke %s failed: status=%d err=%s", r.Spoke, r.Status, r.Error)
		}
	}
	if a.Load() == nil || b.Load() == nil {
		t.Fatal("not all spokes were notified")
	}
	if !h.Revoked("user-42") {
		t.Fatal("subject was not recorded as revoked")
	}
}

func TestLogoutIsResilientToAFailingSpoke(t *testing.T) {
	var good atomic.Value
	ok := fakeSpoke(t, &good)
	defer ok.Close()

	// A spoke that always errors out.
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer bad.Close()

	revs := store.NewRevocations(time.Minute, nil)
	h := hub.New([]hub.Spoke{
		{Name: "healthy", URL: ok.URL},
		{Name: "broken", URL: bad.URL},
	}, revs, []byte(secret), hub.WithTimeout(2*time.Second))

	results := h.Logout(context.Background(), "user-1", "")

	byName := map[string]hub.Result{}
	for _, r := range results {
		byName[r.Spoke] = r
	}
	if !byName["healthy"].OK {
		t.Fatal("healthy spoke should have succeeded")
	}
	if byName["broken"].OK {
		t.Fatal("broken spoke should have reported failure")
	}
	if byName["broken"].Status != http.StatusInternalServerError {
		t.Fatalf("broken spoke status = %d, want 500", byName["broken"].Status)
	}
	// The revocation is still recorded regardless of spoke failures.
	if !h.Revoked("user-1") {
		t.Fatal("subject should be revoked even when a spoke fails")
	}
}
