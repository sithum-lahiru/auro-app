//go:build acceptance

package authorizerserver

import (
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"

	"github.com/Type-B-Digital/auro/internal/generated/authorizerpb"
)

// Requirement: The Authorizer serves Decide over gRPC.
func TestTheAuthorizerServesDecideOverGRPC(t *testing.T) {
	t.Run("a missing database URL", func(t *testing.T) {
		got := runToExit(t, 5*time.Second, map[string]string{"ADDR": freeAddr(t)})
		if got.code == 0 {
			t.Error("the binary exited 0 with ADDR set and DATABASE_URL unset, want a non-zero exit")
		}
		if !strings.Contains(got.stderr, "DATABASE_URL") {
			t.Errorf("stderr doesn't name DATABASE_URL:\n%s", got.stderr)
		}
	})

	// The running Authorizer, which the scenarios below reuse.
	e := newSeededEnv(t)
	a := e.start(t)

	t.Run("scene 2 through the hook's way in", func(t *testing.T) {
		resp, err := a.decide(t, scene2(t))
		wantCode(t, err, codes.OK)
		if resp.GetResult() != authorizerpb.Result_RESULT_DENY {
			t.Errorf("the result is %s, want RESULT_DENY", resp.GetResult())
		}
		if got := resp.GetReasonCode(); got != "forbidden" {
			t.Errorf("the reason code is %q, want forbidden", got)
		}
		if got := resp.GetWinning().GetRule(); got != "no-pii-export-by-vendor-agents" {
			t.Errorf("winning.rule is %q, want no-pii-export-by-vendor-agents", got)
		}
		if got := resp.GetDecisionId(); !uuidPattern.MatchString(got) {
			t.Errorf("decision_id is %q, want a UUID", got)
		}
		if got := resp.GetApplyId(); !uuidPattern.MatchString(got) {
			t.Errorf("apply_id is %q, want a UUID", got)
		}
	})

	t.Run("scene 1 through Connect's way in", func(t *testing.T) {
		resp, err := a.decide(t, scene1())
		wantCode(t, err, codes.OK)
		if resp.GetResult() != authorizerpb.Result_RESULT_DENY {
			t.Errorf("the result is %s, want RESULT_DENY", resp.GetResult())
		}
		if got := resp.GetReasonCode(); got != "forbidden" {
			t.Errorf("the reason code is %q, want forbidden", got)
		}
		if got := resp.GetWinning().GetRule(); got != "no-pii-reads-by-vendor-agents" {
			t.Errorf("winning.rule is %q, want no-pii-reads-by-vendor-agents", got)
		}
	})

	t.Run("a request the contract refuses", func(t *testing.T) {
		e.settle(t)
		before := e.decisionCount(t)

		noActor := scene2(t)
		noActor.Actor = nil
		withToken := scene2(t)
		withToken.ApprovalToken = approvalToken

		for _, c := range []struct {
			what string
			req  *authorizerpb.DecideRequest
		}{
			{"with no actor", noActor},
			{"with an approval token", withToken},
		} {
			_, err := a.decide(t, c.req)
			if got := status.Code(err); got != codes.InvalidArgument {
				t.Errorf("the scene 2 request %s returned %s, want INVALID_ARGUMENT", c.what, got)
				continue
			}
			if strings.Contains(err.Error(), approvalToken) {
				t.Errorf("the message for the scene 2 request %s contains the approval token", c.what)
			}
		}
		e.wantLogUnchanged(t, before)
	})

	t.Run("the gateway's way in is refused over gRPC", func(t *testing.T) {
		e.settle(t)
		decisions, principals := e.decisionCount(t), e.principalCount(t)

		// agent-subject-0004 has no identity, so a request that reached Decide
		// would leave an observed principal behind as well as a row.
		_, err := a.decide(t, &authorizerpb.DecideRequest{
			EntryPoint:     authorizerpb.EntryPoint_ENTRY_POINT_GATEWAY,
			Kind:           authorizerpb.Kind_KIND_DECISION,
			Identification: authorizerpb.Identification_IDENTIFICATION_SIGNED,
			Actor:          principal(authorizerpb.PrincipalType_PRINCIPAL_TYPE_AGENT, agentIssuer, "agent-subject-0004"),
			Action:         authorizerpb.Action_ACTION_INVOKE,
			Resource:       keyed(authorizerpb.ResourceType_RESOURCE_TYPE_MODEL, "model-x"),
		})
		if got := status.Code(err); got != codes.InvalidArgument {
			t.Errorf("Decide returned %s for the gateway's entry point, want INVALID_ARGUMENT", got)
		}
		e.wantLogUnchanged(t, decisions)
		if after := e.principalCount(t); after != principals {
			t.Errorf("registry.principal went from %d rows to %d, want no new row", principals, after)
		}
	})

	t.Run("no rules yet", func(t *testing.T) {
		// "Started 3 seconds ago" is the scenario's given: long enough for the
		// binary to have listened and looked for rules once. The wait for the
		// process's own health keeps a slow start from failing the scenario for a
		// reason it doesn't state.
		bare := newEnv(t)
		b := bare.launch(t)
		b.waitServing(t, healthProcess, readyWait)
		b.waitSinceStart(3 * time.Second)

		b.wantHealth(t, healthProcess, healthpb.HealthCheckResponse_SERVING)
		b.wantHealth(t, healthDecide, healthpb.HealthCheckResponse_NOT_SERVING)

		before := bare.decisionCount(t)
		_, err := b.decide(t, scene2(t))
		if got := status.Code(err); got != codes.Unavailable {
			t.Errorf("Decide returned %s with no rules, want UNAVAILABLE", got)
		}
		bare.wantLogUnchanged(t, before)
	})
}
