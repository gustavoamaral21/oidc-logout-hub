// Command app is a minimal demo "spoke" application. It keeps in-memory
// sessions and exposes a back-channel logout endpoint that the hub calls. It
// exists only to demonstrate the logout cascade end to end.
package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/gustavoamaral21/oidc-logout-hub/internal/signer"
)

type sessions struct {
	mu     sync.Mutex
	active map[string]bool
}

func (s *sessions) set(subject string, on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active[subject] = on
}

func (s *sessions) get(subject string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active[subject]
}

func main() {
	addr := envOr("APP_ADDR", ":9000")
	name := envOr("APP_NAME", "demo-app")
	secret := os.Getenv("APP_SECRET")

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("app", name)
	if secret == "" {
		log.Error("APP_SECRET is required")
		os.Exit(1)
	}

	sess := &sessions{active: make(map[string]bool)}
	mux := http.NewServeMux()

	// POST /login?subject=alice  -> starts a local session
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		subject := r.URL.Query().Get("subject")
		if subject == "" {
			http.Error(w, "subject required", http.StatusBadRequest)
			return
		}
		sess.set(subject, true)
		log.Info("session started", "subject", subject)
		writeJSON(w, http.StatusOK, map[string]any{"app": name, "subject": subject, "active": true})
	})

	// GET /session?subject=alice -> reports whether the local session is active
	mux.HandleFunc("GET /session", func(w http.ResponseWriter, r *http.Request) {
		subject := r.URL.Query().Get("subject")
		writeJSON(w, http.StatusOK, map[string]any{"app": name, "subject": subject, "active": sess.get(subject)})
	})

	// POST /backchannel-logout -> called by the hub (signed) to kill the session
	mux.HandleFunc("POST /backchannel-logout", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
		if !signer.Verify([]byte(secret), body, r.Header.Get(signer.Header)) {
			log.Warn("rejected unsigned back-channel logout")
			http.Error(w, "invalid signature", http.StatusUnauthorized)
			return
		}
		var msg struct {
			Subject string `json:"subject"`
			Reason  string `json:"reason"`
		}
		if err := json.Unmarshal(body, &msg); err != nil || msg.Subject == "" {
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		sess.set(msg.Subject, false)
		log.Info("session ended via hub", "subject", msg.Subject, "reason", msg.Reason)
		w.WriteHeader(http.StatusNoContent)
	})

	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Info("demo app listening", "addr", addr)
	if err := srv.ListenAndServe(); err != nil {
		log.Error("serve", "err", err)
		os.Exit(1)
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
