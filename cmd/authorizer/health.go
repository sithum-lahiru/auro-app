package main

import (
	"context"
	"fmt"
	"net"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"

	"github.com/Type-B-Digital/auro/internal/authorizer"
)

// maxAge is how old the rules in force may be before the Authorizer reports
// that it can't decide: three missed rebuilds (decision 13). It still answers
// from them until the 24-hour limit.
const maxAge = 15 * time.Minute

// maxWait is how long a hook record may wait to be written before the
// Authorizer reports that it can't decide (decision 13). It still answers:
// readiness only raises a signal.
const maxWait = 60 * time.Second

// decideService is the health service that says whether the Authorizer can
// decide, not only whether it's up.
const decideService = "auro.authorizer.v1.AuthorizerService"

// health answers grpc.health.v1 from what is in force when it's asked. Nothing
// reports to it, so readiness doesn't depend on what built the rules.
type health struct {
	healthpb.UnimplementedHealthServer
	rules authorizer.Rules
	queue interface{ Oldest() (time.Time, bool) } // nil when nothing is queued
	now   func() time.Time
}

// Check answers for the two names the Authorizer has: "" is SERVING while the
// process serves, and decideService only while it also holds rules built
// recently, whatever built them, and no hook record has waited too long to be
// written.
func (h *health) Check(_ context.Context, in *healthpb.HealthCheckRequest) (*healthpb.HealthCheckResponse, error) {
	answer := healthpb.HealthCheckResponse_SERVING
	switch in.GetService() {
	case "":
	case decideService:
		if !h.ready() {
			answer = healthpb.HealthCheckResponse_NOT_SERVING
		}
	default:
		return nil, status.Error(codes.NotFound, "unknown service")
	}
	return &healthpb.HealthCheckResponse{Status: answer}, nil
}

// ready is whether rules built in the last 15 minutes are in force, and the
// hook's writes keep up.
func (h *health) ready() bool {
	if h.rules == nil {
		return false
	}
	now := h.now()
	if rs, ok := h.rules.Current(now); !ok || now.Sub(rs.BuiltAt()) > maxAge {
		return false
	}
	if h.queue != nil {
		if oldest, waiting := h.queue.Oldest(); waiting && now.Sub(oldest) > maxWait {
			return false
		}
	}
	return true
}

// healthcheck asks the server on addr's port for a service's health, through
// the loopback interface. The image has no shell, so Compose runs the binary
// with -healthcheck or -readycheck.
func healthcheck(addr, name string) error {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("ADDR %q: %w", addr, err)
	}
	conn, err := grpc.NewClient(net.JoinHostPort("127.0.0.1", port), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	resp, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{Service: name})
	if err != nil {
		return err
	}
	if resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		return fmt.Errorf("health service %q is %s", name, resp.GetStatus())
	}
	return nil
}
