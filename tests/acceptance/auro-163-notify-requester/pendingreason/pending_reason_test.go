//go:build acceptance

// Package pendingreason holds the locked acceptance tests of AURO-163's
// tool-access delta, written from the plan before any code exists (ADR-007,
// ADR-008). They call ExtMcp over its contract, agentgateway's ext_mcp.proto as
// AURO-25 vendored and generated it: extmcp.Register on an in-process gRPC
// server (bufconn), over toolaccess.New with a fake Decider that answers every
// call as the scenario's pending decision, and an extmcppb client sending
// tools/call as the gateway does. They use only names already on develop, so
// they compile before the change and verify it from group 1 (tasks.md, 1.4).
// None needs a database, Docker or a built binary.
//
// The Test is the delta's one requirement, and each subtest one of its
// scenarios, by name.
package pendingreason

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"sync"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Type-B-Digital/auro/internal/extmcp"
	"github.com/Type-B-Digital/auro/internal/generated/extmcppb"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/toolaccess"
)

// The scenario's pending decision, as specs/tool-access/spec.md's delta gives it.
const (
	approvalID = "0b9c6f1e-4d7a-4c3e-9a51-2f8e7d6c5b4a"
	reason     = "Waiting for approval under case-updates-need-approval in the Privacy Act starter."
	toldReason = "Auro Approvals will message you when it's decided."
)

// The fictional identities the gateway puts in metadata_context, as the
// tool-access spec's own scenarios name them.
const (
	idpIssuer       = "https://idp.northwind.example"
	applicantHelper = "applicant-helper"
	intakeAgent     = "intake-agent"
	mayaSubject     = "maya.chen"
)

// fakeDecider is toolaccess.Decider answering every call with one decision, and
// keeping what Decide was asked.
type fakeDecider struct {
	decision policy.Decision

	mu    sync.Mutex
	asked []policy.Request
}

func (f *fakeDecider) Decide(_ context.Context, r policy.Request) (policy.Decision, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, r)
	return f.decision, nil
}

func (f *fakeDecider) Preview(_ context.Context, _ policy.Request) (policy.Decision, error) {
	return f.decision, nil
}

func (f *fakeDecider) requests() []policy.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]policy.Request(nil), f.asked...)
}

// pending is the scenario's pending decision for update_case.
func pending() policy.Decision {
	return policy.Decision{
		ID:         uuid.Must(uuid.NewV7()),
		Result:     policy.ResultPending,
		Reason:     reason,
		ReasonCode: policy.ReasonApprovalRequired,
		ApprovalID: uuid.MustParse(approvalID),
	}
}

// extMcp serves ExtMcp over d on an in-process gRPC server, and returns a client
// of it.
func extMcp(t *testing.T, d toolaccess.Decider) extmcppb.ExtMcpClient {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	extmcp.Register(srv, toolaccess.New(d), slog.New(slog.NewJSONHandler(io.Discard, nil)))
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///extmcp",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial the in-process ExtMcp: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return extmcppb.NewExtMcpClient(conn)
}

// callUpdateCase sends a tools/call of update_case on the case-system target, as
// the gateway does, from agent, acting for the person whose subject is person,
// or for nobody when person is "". It returns the AuthorizationError it got.
func callUpdateCase(t *testing.T, client extmcppb.ExtMcpClient, agent, person string) *extmcppb.AuthorizationError {
	t.Helper()
	oboIssuer := ""
	if person != "" {
		oboIssuer = idpIssuer
	}
	metadata, err := structpb.NewStruct(map[string]any{
		"auro_issuer":      idpIssuer,
		"auro_subject":     agent,
		"auro_obo_issuer":  oboIssuer,
		"auro_obo_subject": person,
	})
	if err != nil {
		t.Fatalf("build metadata_context: %v", err)
	}
	res, err := client.CheckRequest(t.Context(), &extmcppb.McpRequest{
		ServiceNames:    []string{"case-system"},
		Method:          "tools/call",
		MetadataContext: metadata,
		McpRequest:      []byte(`{"name": "update_case", "arguments": {"case_id": "A-1042"}}`),
	})
	if err != nil {
		t.Fatalf("CheckRequest for tools/call: %v", err)
	}
	refusal := res.GetError()
	if refusal == nil {
		t.Fatalf("CheckRequest answered %v, want an error result for a pending call", res)
	}
	return refusal
}

// Requirement: A pending reply tells the person they'll hear back.
func TestAPendingReplyTellsThePersonTheyllHearBack(t *testing.T) {
	t.Run("for Maya", func(t *testing.T) {
		d := &fakeDecider{decision: pending()}
		refusal := callUpdateCase(t, extMcp(t, d), applicantHelper, mayaSubject)

		asked := d.requests()
		if len(asked) != 1 || asked[0].OnBehalfOf == nil || asked[0].OnBehalfOf.Subject != mayaSubject {
			t.Fatalf("setup: Decide was asked %+v, want one request for the Applicant helper acting for %s", asked, mayaSubject)
		}

		want := reason + " " + toldReason + " Approval ID: " + approvalID
		if got := refusal.GetReason(); got != want {
			t.Errorf("the reason is\n  %q\nwant exactly\n  %q", got, want)
		}
		var mcpError map[string]any
		if err := json.Unmarshal(refusal.GetMcpError(), &mcpError); err != nil || mcpError == nil {
			t.Fatalf("the mcp_error is not a JSON object (%v):\n%s", err, refusal.GetMcpError())
		}
		if message, _ := mcpError["message"].(string); message != want {
			t.Errorf("the mcp_error's message is %v, want the same reason, %q:\n%s", mcpError["message"], want, refusal.GetMcpError())
		}
	})

	t.Run("for nobody", func(t *testing.T) {
		d := &fakeDecider{decision: pending()}
		refusal := callUpdateCase(t, extMcp(t, d), intakeAgent, "")

		asked := d.requests()
		if len(asked) != 1 || asked[0].OnBehalfOf != nil {
			t.Fatalf("setup: Decide was asked %+v, want one request for the intake agent acting for nobody", asked)
		}

		want := reason + " Approval ID: " + approvalID
		if got := refusal.GetReason(); got != want {
			t.Errorf("the reason is\n  %q\nwant exactly\n  %q", got, want)
		}
	})
}
