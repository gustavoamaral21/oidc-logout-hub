// Command hub runs the single-logout orchestrator. It exposes a small HTTP API
// that receives logout events and fans them out to the configured spokes.
package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gustavoamaral21/oidc-logout-hub/internal/hub"
	"github.com/gustavoamaral21/oidc-logout-hub/internal/store"
)

func main() {
	addr := flag.String("addr", envOr("HUB_ADDR", ":8080"), "listen address")
	secret := flag.String("secret", os.Getenv("HUB_SECRET"), "shared secret for signing back-channel calls")
	spokesArg := flag.String("spokes", os.Getenv("HUB_SPOKES"), "comma-separated name=url list of spoke logout endpoints")
	ttl := flag.Duration("revocation-ttl", 24*time.Hour, "how long a subject stays revoked (pull model)")
	flag.Parse()

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	if *secret == "" {
		log.Error("a shared secret is required (--secret or HUB_SECRET)")
		os.Exit(1)
	}
	spokes, err := parseSpokes(*spokesArg)
	if err != nil {
		log.Error("invalid --spokes", "err", err)
		os.Exit(1)
	}
	if len(spokes) == 0 {
		log.Warn("no spokes configured; logout events will only be recorded, not propagated")
	}

	h := hub.New(spokes, store.NewRevocations(*ttl, nil), []byte(*secret))
	srv := &http.Server{
		Addr:              *addr,
		Handler:           h.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Info("logout hub listening", "addr", *addr, "spokes", len(spokes))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("serve", "err", err)
			os.Exit(1)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// parseSpokes parses "name=url,name=url" into a slice of spokes.
func parseSpokes(s string) ([]hub.Spoke, error) {
	var spokes []hub.Spoke
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, url, ok := strings.Cut(part, "=")
		if !ok || strings.TrimSpace(name) == "" || strings.TrimSpace(url) == "" {
			return nil, &parseError{part}
		}
		spokes = append(spokes, hub.Spoke{Name: strings.TrimSpace(name), URL: strings.TrimSpace(url)})
	}
	return spokes, nil
}

type parseError struct{ part string }

func (e *parseError) Error() string { return "expected name=url, got " + e.part }
