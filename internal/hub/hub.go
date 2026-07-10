// Package hub implements a hub-and-spoke single-logout orchestrator: when a
// user logs out of one application, the hub fans the logout out to every other
// registered application (spoke) over an authenticated back channel, and
// records the revocation so applications can also pull the state.
package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/gustavoamaral21/oidc-logout-hub/internal/signer"
	"github.com/gustavoamaral21/oidc-logout-hub/internal/store"
)

// Spoke is a downstream application that must be logged out.
type Spoke struct {
	Name string
	URL  string // back-channel logout endpoint
}

// Result reports the outcome of notifying a single spoke.
type Result struct {
	Spoke  string `json:"spoke"`
	OK     bool   `json:"ok"`
	Status int    `json:"status,omitempty"`
	Error  string `json:"error,omitempty"`
}

type logoutMsg struct {
	Subject string `json:"subject"`
	Reason  string `json:"reason,omitempty"`
}

// Hub fans logout events out to spokes and tracks revoked subjects.
type Hub struct {
	spokes  []Spoke
	revs    *store.Revocations
	secret  []byte
	client  *http.Client
	timeout time.Duration
}

// Option customises a Hub.
type Option func(*Hub)

// WithHTTPClient overrides the HTTP client used for back-channel calls.
func WithHTTPClient(c *http.Client) Option { return func(h *Hub) { h.client = c } }

// WithTimeout sets the per-spoke request timeout.
func WithTimeout(d time.Duration) Option { return func(h *Hub) { h.timeout = d } }

// New builds a Hub for the given spokes, revocation store and shared secret.
func New(spokes []Spoke, revs *store.Revocations, secret []byte, opts ...Option) *Hub {
	h := &Hub{
		spokes:  spokes,
		revs:    revs,
		secret:  secret,
		client:  &http.Client{},
		timeout: 5 * time.Second,
	}
	for _, o := range opts {
		o(h)
	}
	return h
}

// Logout records the revocation and notifies every spoke concurrently,
// returning one Result per spoke. A slow or failing spoke never blocks the
// others.
func (h *Hub) Logout(ctx context.Context, subject, reason string) []Result {
	h.revs.Revoke(subject)

	results := make([]Result, len(h.spokes))
	var wg sync.WaitGroup
	for i, sp := range h.spokes {
		wg.Add(1)
		go func(i int, sp Spoke) {
			defer wg.Done()
			results[i] = h.notify(ctx, sp, subject, reason)
		}(i, sp)
	}
	wg.Wait()
	return results
}

func (h *Hub) notify(ctx context.Context, sp Spoke, subject, reason string) Result {
	body, _ := json.Marshal(logoutMsg{Subject: subject, Reason: reason})

	cctx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(cctx, http.MethodPost, sp.URL, bytes.NewReader(body))
	if err != nil {
		return Result{Spoke: sp.Name, Error: err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(signer.Header, signer.Sign(h.secret, body))

	resp, err := h.client.Do(req)
	if err != nil {
		return Result{Spoke: sp.Name, Error: err.Error()}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	ok := resp.StatusCode >= 200 && resp.StatusCode < 300
	return Result{Spoke: sp.Name, OK: ok, Status: resp.StatusCode}
}

// Revoked reports whether subject is currently revoked (pull model).
func (h *Hub) Revoked(subject string) bool { return h.revs.Revoked(subject) }

// Handler returns the hub's HTTP API.
func (h *Hub) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /v1/logout", h.handleLogout)
	mux.HandleFunc("GET /v1/revoked", h.handleRevoked)
	return mux
}

func (h *Hub) handleLogout(w http.ResponseWriter, r *http.Request) {
	var msg logoutMsg
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&msg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	if msg.Subject == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "subject is required"})
		return
	}
	results := h.Logout(r.Context(), msg.Subject, msg.Reason)
	writeJSON(w, http.StatusOK, map[string]any{"subject": msg.Subject, "results": results})
}

func (h *Hub) handleRevoked(w http.ResponseWriter, r *http.Request) {
	subject := r.URL.Query().Get("subject")
	if subject == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "subject query param is required"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"subject": subject, "revoked": h.Revoked(subject)})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
