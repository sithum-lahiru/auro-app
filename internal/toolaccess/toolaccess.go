// Package toolaccess decides which MCP tools an agent may see and call, through
// the Authorizer's decision contract (AURO-25, ADR-009). It knows nothing of
// agentgateway: internal/extmcp is its transport. It has no transport, no SQL
// and no logging (ADR-028), and no request or decision types of its own.
package toolaccess

import (
	"context"

	"github.com/Type-B-Digital/auro/internal/policy"
)

// Decider is the Authorizer's decision contract (AURO-89), as this package
// uses it. D-001 fills it, backed by Cedar (ADR-029).
type Decider interface {
	// Decide decides and records a call, and opens an approval on pending.
	Decide(ctx context.Context, r policy.Request) (policy.Decision, error)
	// Preview answers as Decide would, but records nothing, opens no
	// approval and consumes no token. AURO-89's decision 8 (ADR-031).
	Preview(ctx context.Context, r policy.Request) (policy.Decision, error)
}

// Service filters tool lists and checks tool calls.
type Service struct {
	d Decider
}

// New returns a Service that asks d.
func New(d Decider) *Service {
	return &Service{d: d}
}

// Filter returns the tools the agent may see, in their original order: each
// one Preview allows, marks pending, or denies as forbidden. A tool whose
// Preview errors, or that any other deny refuses, is left out. It never calls
// Decide, so listing records nothing and opens no approval. onBehalfOf is the
// person the agent acts for, or nil when it acts for no one.
func (s *Service) Filter(ctx context.Context, agent policy.Principal, onBehalfOf *policy.Principal, tools []policy.Tool) []policy.Tool {
	kept := make([]policy.Tool, 0, len(tools))
	for _, t := range tools {
		d, err := s.d.Preview(ctx, request(agent, onBehalfOf, t))
		if err != nil {
			continue
		}
		// A pending tool is offered, so the agent can ask for approval by
		// calling it (ADR-024). Only Check's Decide opens the approval. A
		// forbidden tool is offered too, so a call to it reaches Decide, which
		// denies it and records the attempt.
		forbidden := d.Result == policy.ResultDeny && d.ReasonCode == policy.ReasonForbidden
		if d.Result == policy.ResultAllow || d.Result == policy.ResultPending || forbidden {
			kept = append(kept, t)
		}
	}
	return kept
}

// Check decides one call through Decide. On an error, it returns the deny
// the contract returns with it, and a decision that came back with an error
// is a deny whatever its result says.
func (s *Service) Check(ctx context.Context, agent policy.Principal, onBehalfOf *policy.Principal, t policy.Tool, token policy.Token) policy.Decision {
	r := request(agent, onBehalfOf, t)
	r.ApprovalToken = token
	d, err := s.d.Decide(ctx, r)
	if err != nil {
		d.Result = policy.ResultDeny
	}
	return d
}

// request is what both methods ask. Nothing else is set, so a call's
// arguments can't reach the Decider (ADR-022).
func request(agent policy.Principal, onBehalfOf *policy.Principal, t policy.Tool) policy.Request {
	return policy.Request{
		EntryPoint:     policy.EntryPointGateway,
		Kind:           policy.KindDecision,
		Identification: policy.IdentificationSigned,
		Actor:          agent,
		OnBehalfOf:     onBehalfOf,
		Action:         policy.ActionCall,
		Resource:       &policy.Resource{Type: policy.ResourceTool, Tool: t},
	}
}
