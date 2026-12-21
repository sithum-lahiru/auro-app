// Command authorizer is the one decision engine (ADR-004, ADR-018, ADR-029).
//
// It serves auro.authorizer.v1, the gateway's ext_authz check, ExtMcp, OTLP's
// LogsService for the gateway's reports (AURO-336) and grpc.health.v1 over
// plain gRPC on one port, which is never published. It
// decides with D-002's rules, rebuilt from the registry at start and every 5
// minutes, and answers unavailable while it holds none.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/authorizer"
	"github.com/Type-B-Digital/auro/internal/authorizerrpc"
	"github.com/Type-B-Digital/auro/internal/buildinfo"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
	"github.com/Type-B-Digital/auro/internal/extauthz"
	"github.com/Type-B-Digital/auro/internal/extmcp"
	"github.com/Type-B-Digital/auro/internal/gatewaylog"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/toolaccess"
)

const service = "authorizer"

// queueSize is how many hook records wait to be written before the hook
// answers unavailable (decision 10).
const queueSize = 1024

// queue holds the hook's records until they're written. decisionlog.Queue
// fills it.
type queue interface {
	Run(ctx context.Context) error
	Oldest() (time.Time, bool)
}

// maxRequest is the largest message the server reads. The gateway's check
// carries a request body of up to 8 MiB (design.md, "The gateway's check").
const maxRequest = 16 << 20

func main() {
	version := flag.Bool("version", false, "print the version and exit")
	check := flag.Bool("healthcheck", false, "exit 0 when the server at ADDR answers its health check")
	ready := flag.Bool("readycheck", false, "exit 0 only when the server at ADDR also holds rules to decide with")
	cases := flag.String("cases", "", "answer each case in a PolicyCaseFile with the registry's rules, and exit")
	flag.Parse()
	if *version {
		fmt.Println(buildinfo.String(service))
		return
	}
	if flagSet("cases") {
		os.Exit(runCases(context.Background(), *cases, flag.Args(), os.Getenv("DATABASE_URL"), os.Stdout, os.Stderr))
	}

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:9090" // the image sets ADDR=:9090
	}

	// The checks read ADDR alone, so the container's healthcheck needs no login.
	if *check || *ready {
		name := ""
		if *ready {
			name = decideService
		}
		if err := healthcheck(addr, name); err != nil {
			fmt.Fprintln(os.Stderr, "authorizer:", err)
			os.Exit(1)
		}
		return
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	// The gateway's check logs a call it refuses through the default logger.
	slog.SetDefault(logger)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, addr, os.Getenv("DATABASE_URL"), logger); err != nil {
		fmt.Fprintln(os.Stderr, "authorizer:", err)
		os.Exit(1)
	}
}

// run serves on addr until ctx ends. Anything missing or wrong stops it before
// it listens, naming the value.
func run(ctx context.Context, addr, databaseURL string, logger *slog.Logger) error {
	if databaseURL == "" {
		return errors.New("DATABASE_URL is not set")
	}
	// The pool connects on first use, so a database that isn't up yet doesn't
	// stop the start: decisions answer unavailable until it is.
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("DATABASE_URL: %w", err)
	}
	defer pool.Close()

	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("ADDR %q: %w", addr, err)
	}
	// Until the first good build, every request answers unavailable and the
	// named health service is NOT_SERVING (decision 12). The loop stops when run
	// returns, however it returns, and a build in flight finishes before the
	// pool closes.
	var h policy.Holder
	defer background(ctx, freshness[*policy.Snapshot]{
		build:   build(pool),
		swap:    h.Swap,
		inForce: func() bool { return h.Current(time.Now()) != nil },
		log:     logger,
		wait:    time.After,
	}.run)()

	// A hook decision answers once its record is queued (ADR-023).
	rules := held{&h}
	w := decisionlog.NewWriter(pool)
	q := decisionlog.NewQueue(w, queueSize, logger)
	svc := authorizer.New(serviceConfig(pool, rules, w, q, logger))
	return serve(ctx, lis, svc, w, &policy.Previewer{Holder: &h}, rules, q, time.Minute, logger)
}

// tools is the one Decider AURO-25's toolaccess asks (its design.md, and
// AURO-107's "Wiring, if this lands last"): AURO-18's Decide, which records a
// tools/call, and AURO-107's Preview, which filters a tools/list and records
// nothing. Both read the same Holder.
type tools struct {
	*authorizer.Service
	*policy.Previewer
}

// serviceConfig is the Service run serves: the rules in force, the log, the
// hook's queue, and approvals.Retries over the same pool, which opens a gate's
// approval in its pending row's transaction and lets a retry through once
// (ADR-032).
func serviceConfig(pool *pgxpool.Pool, rules authorizer.Rules, w *decisionlog.Writer, q *decisionlog.Queue, logger *slog.Logger) authorizer.Config {
	return authorizer.Config{Rules: rules, Log: w, Deferred: q, Approvals: approvals.NewRetries(pool), Logger: logger}
}

// background runs fn in a goroutine, with a context that ends with ctx or when
// stop is called. stop waits for fn to return, so a server that fails early
// isn't held open by work that only ends on a signal.
func background(ctx context.Context, fn func(context.Context)) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn(ctx)
	}()
	return func() {
		cancel()
		<-done
	}
}

// serve answers on lis until ctx ends, then stops within 10 seconds, drains
// the hook's queue for up to 10 more, and logs the latency summary. A server
// that stops on its own shuts down the same way, and serve returns its error.
// While it serves, it logs the summary every interval, which run sets to a
// minute. q may be nil, when nothing is queued. preview reads the same rules
// as svc, and a Previewer with no Holder answers unavailable. reports writes
// the gateway's reports of allowed calls (AURO-336).
func serve(ctx context.Context, lis net.Listener, svc *authorizer.Service, reports gatewaylog.Writer, preview *policy.Previewer, rules authorizer.Rules, q queue, every time.Duration, logger *slog.Logger) error {
	srv := grpc.NewServer(grpc.MaxRecvMsgSize(maxRequest), grpc.UnaryInterceptor(authorizerrpc.Interceptor(logger)))
	authorizerrpc.Register(srv, svc)
	extauthz.Register(srv, svc)
	extmcp.Register(srv, toolaccess.New(tools{svc, preview}), logger)
	gatewaylog.Register(srv, reports, logger)
	h := &health{rules: rules, now: time.Now}
	if q != nil {
		h.queue = q
	}
	healthpb.RegisterHealthServer(srv, h)

	// The queue writes until the server has stopped, so a call still in flight
	// can queue its record, and then drains.
	queueCtx, stopQueue := context.WithCancel(context.Background())
	defer stopQueue()
	drained := make(chan struct{})
	go func() {
		if q != nil {
			_ = q.Run(queueCtx)
		}
		close(drained)
	}()

	served := make(chan error, 1)
	go func() { served <- srv.Serve(lis) }()
	logger.Info("listening", "service", service, "addr", lis.Addr().String(), "version", buildinfo.Version, "commit", buildinfo.Commit)

	// shutdown gives calls in flight 10 seconds, then closes every connection,
	// and only then drains the queue, so no call can queue a record after the
	// drain has counted what's left (ADR-021).
	shutdown := func() {
		stopped := make(chan struct{})
		go func() {
			srv.GracefulStop()
			close(stopped)
		}()
		select {
		case <-stopped:
		case <-time.After(10 * time.Second):
			srv.Stop()
		}
		stopQueue()
		<-drained
		svc.Summary(true)
	}

	summary := time.NewTicker(every)
	defer summary.Stop()
	for {
		select {
		case err := <-served:
			// The listener failed, but connections already open are still
			// answered until shutdown closes them.
			shutdown()
			return fmt.Errorf("serve: %w", err)
		case <-summary.C:
			svc.Summary(false)
		case <-ctx.Done():
			shutdown()
			return nil
		}
	}
}
