// Command registry serves the Auro API, approvals and the console (ADR-002, ADR-015).
//
// It signs people in to the console and serves /api/ to them, with the health
// endpoint beside them. Approvals arrive with their ticket.
package main

import (
	"context"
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

	"github.com/Type-B-Digital/auro/internal/buildinfo"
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

	// Serving needs a complete configuration. Anything missing or wrong stops the
	// binary here, naming it, so a deployment never serves an open console.
	handlers, pool, err := newHandler(os.Getenv, logger)
	if err != nil {
		fmt.Fprintln(os.Stderr, "registry:", err)
		os.Exit(1)
	}
	defer pool.Close()

	srv := &http.Server{Addr: addr, Handler: handlers.public, ReadHeaderTimeout: 10 * time.Second}
	// The internal listener serves only the Teams bot's answers, and nothing
	// publishes it (AURO-28). It stops on the same signal as the public one, and
	// either one failing stops the binary.
	var internal *http.Server
	if handlers.internalAddr != "" {
		internal = &http.Server{Addr: handlers.internalAddr, Handler: handlers.internal, ReadHeaderTimeout: 10 * time.Second}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		if internal != nil {
			_ = internal.Shutdown(shutdownCtx)
		}
	}()

	// The notifier expires approvals and sends cards, on one replica at a time,
	// and Watch logs it if it stops ticking. /healthz doesn't change for either
	// (AURO-28's design.md).
	go func() { _ = handlers.notifier.Run(ctx) }()
	go handlers.notifier.Watch(ctx)

	if internal != nil {
		go func() {
			logger.Info("listening", "service", service, "listener", "internal", "addr", internal.Addr)
			if err := internal.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				logger.Error("server stopped", "listener", "internal", "err", err)
				pool.Close()
				os.Exit(1)
			}
		}()
	}

	logger.Info("listening", "service", service, "addr", addr, "version", buildinfo.Version, "commit", buildinfo.Commit)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server stopped", "err", err)
		pool.Close()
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
