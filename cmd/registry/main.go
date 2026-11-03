// Command registry serves the Auro API, approvals and the console (ADR-002, ADR-015).
//
// The API and approvals arrive with their tickets. Today it serves the health
// endpoint and the embedded console, which is what the image has to prove.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Type-B-Digital/auro/internal/api/generated"
	"github.com/Type-B-Digital/auro/internal/buildinfo"
	"github.com/Type-B-Digital/auro/internal/console"
	"github.com/Type-B-Digital/auro/internal/db"
)

const service = "registry"

func main() {
	version := flag.Bool("version", false, "print the version and exit")
	check := flag.Bool("healthcheck", false, "call this server's /healthz, exit 0 on a 200 and 1 otherwise")
	migrate := flag.Bool("migrate", false, "run the database migrations as AURO_MIGRATE_DATABASE_URL and exit")
	flag.Parse()
	if *version {
		fmt.Println(buildinfo.String(service))
		return
	}

	// Before anything else reads configuration, because the migrate service holds
	// only AURO_MIGRATE_DATABASE_URL (AURO-67).
	if *migrate {
		if err := runMigrate(os.Getenv("AURO_MIGRATE_DATABASE_URL")); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080" // the image sets ADDR=:8080
	}

	if *check {
		if err := healthcheck(addr); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz)
	mux.Handle("GET "+console.Path, console.Handler())

	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	logger.Info("listening", "service", service, "addr", addr, "version", buildinfo.Version, "commit", buildinfo.Commit)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

// runMigrate runs the pending migrations. The image has no shell, so the one-shot
// migrate service runs them through this binary.
func runMigrate(url string) error {
	if url == "" {
		return errors.New("AURO_MIGRATE_DATABASE_URL is not set")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return db.Migrate(ctx, url)
}

// healthz answers with the contract's Health model (ADR-014).
func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(generated.Health{
		Status:  generated.Ok,
		Service: service,
		Version: buildinfo.Version,
	})
}

// healthcheck calls this server's own /healthz through the loopback interface.
// The image has no shell or curl, so Compose runs the binary with -healthcheck.
func healthcheck(addr string) error {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("ADDR %q: %w", addr, err)
	}

	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + net.JoinHostPort("127.0.0.1", port) + "/healthz")
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("/healthz answered %d", resp.StatusCode)
	}
	return nil
}
