// Package extmcp serves agentgateway's ExtMcp for the MCP routes (ADR-018):
// it filters each tools/list result and checks each tools/call, through
// toolaccess. It is the only package that imports extmcppb (ADR-009), and it
// reads identity only from the four values the gateway passes in
// metadata_context, as AURO-18 reads them for extAuthz.
package extmcp

import (
	"context"
	"encoding/json"
	"log/slog"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Type-B-Digital/auro/internal/generated/extmcppb"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/toolaccess"
)

// The two methods the gateway config sends here, each at one phase.
const (
	methodList = "tools/list" // CheckResponse
	methodCall = "tools/call" // CheckRequest
)

// identity holds the four keys the gateway sets from the verified token, in
// the order identify reads them.
var identity = [4]string{"auro_issuer", "auro_subject", "auro_obo_issuer", "auro_obo_subject"}

// keyApprovalToken is set from headerApprovalToken. A call with no header has
// no key, which is no token, not a refusal.
const (
	keyApprovalToken    = "auro_approval_token"
	headerApprovalToken = "x-auro-approval-token"
)

// pendingCode is the JSON-RPC error code of a call waiting for approval, as
// the AURO-7 spike's stub sent it.
const pendingCode = -32001

// What a client reads when nothing names a reason. None holds a request value.
const (
	unidentifiedReason = "Auro couldn't identify the agent, so the call is blocked."
	deniedReason       = "Auro blocked this call."
	methodReason       = "Auro's tool check isn't configured for this method."
	malformedReason    = "Auro couldn't read this MCP message."
)

// toldReason goes in a pending reply when the call names a person, because
// the registry messages them once the approval is decided (AURO-163). It names
// Auro's own app, never a vendor (ADR-009).
const toldReason = "Auro Approvals will message you when it's decided."

// Register adds ExtMcp to s. log takes extmcp.refused, and nil means
// slog.Default().
func Register(s grpc.ServiceRegistrar, svc *toolaccess.Service, log *slog.Logger) {
	if log == nil {
		log = slog.Default()
	}
	extmcppb.RegisterExtMcpServer(s, &server{svc: svc, log: log})
}

type server struct {
	extmcppb.UnimplementedExtMcpServer
	svc *toolaccess.Service
	log *slog.Logger
}

// CheckResponse filters a tools/list result. It returns the result with only
// the tools Filter keeps, and every other field as it came.
func (s *server) CheckResponse(ctx context.Context, in *extmcppb.McpResponse) (*extmcppb.McpResponseResult, error) {
	if in.GetMethod() != methodList {
		return &extmcppb.McpResponseResult{Result: &extmcppb.McpResponseResult_Error{Error: invalid(methodReason)}}, nil
	}
	var result map[string]json.RawMessage
	var listed []json.RawMessage
	if json.Unmarshal(in.GetMcpResponse(), &result) != nil || result == nil || json.Unmarshal(result["tools"], &listed) != nil {
		return &extmcppb.McpResponseResult{Result: &extmcppb.McpResponseResult_Error{Error: invalid(malformedReason)}}, nil
	}

	kept := make([]json.RawMessage, 0, len(listed))
	if agent, onBehalfOf, ok := s.identify(ctx, methodList, in.GetMetadataContext()); ok {
		connector := connector(in.GetServiceNames())
		tools := make([]policy.Tool, len(listed))
		for i, raw := range listed {
			name, err := toolName(raw)
			if err != nil {
				return &extmcppb.McpResponseResult{Result: &extmcppb.McpResponseResult_Error{Error: invalid(malformedReason)}}, nil
			}
			// A tool with no name fails Validate, so Filter leaves it out.
			tools[i] = policy.Tool{Connector: connector, Name: name}
		}
		allowed := map[string]bool{}
		for _, t := range s.svc.Filter(ctx, agent, onBehalfOf, tools) {
			allowed[t.Name] = true
		}
		for i, raw := range listed {
			if allowed[tools[i].Name] {
				kept = append(kept, raw)
			}
		}
	}

	// Each tool and every other field keeps its JSON value. Encoding again
	// compacts it and escapes <, > and &, which a JSON reader reads the same.
	tools, err := json.Marshal(kept)
	if err != nil {
		return nil, err
	}
	result["tools"] = tools
	out, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	return &extmcppb.McpResponseResult{Result: &extmcppb.McpResponseResult_Mutated{Mutated: out}}, nil
}

// CheckRequest decides a tools/call. Only an allow passes, with the approval
// token's header removed, so the MCP server never sees it.
func (s *server) CheckRequest(ctx context.Context, in *extmcppb.McpRequest) (*extmcppb.McpRequestResult, error) {
	if in.GetMethod() != methodCall {
		return refused(invalid(methodReason)), nil
	}
	// Only the name is decoded. The arguments are never read, logged or
	// passed on (ADR-022).
	name, err := toolName(in.GetMcpRequest())
	if err != nil || name == "" {
		return refused(invalid(malformedReason)), nil
	}

	md := in.GetMetadataContext()
	agent, onBehalfOf, ok := s.identify(ctx, methodCall, md)
	if !ok {
		return refused(denied(unidentifiedReason, nil)), nil
	}
	tool := policy.Tool{Connector: connector(in.GetServiceNames()), Name: name}
	token := policy.Token(md.GetFields()[keyApprovalToken].GetStringValue())

	d := s.svc.Check(ctx, agent, onBehalfOf, tool, token)
	switch d.Result {
	case policy.ResultAllow:
		return &extmcppb.McpRequestResult{
			Result:         &extmcppb.McpRequestResult_Pass{Pass: &extmcppb.Pass{}},
			HeaderMutation: &extmcppb.HeaderMutation{Remove: []string{headerApprovalToken}},
		}, nil
	case policy.ResultPending:
		// The gateway passes on only the reason (ADR-018), so it carries the
		// approval ID, always last: the intake agent finds it there. With a
		// person named, it also says a message is coming. mcp_error is kept
		// for a release that passes it on.
		reason := d.Reason
		if onBehalfOf != nil {
			reason += " " + toldReason
		}
		reason += " Approval ID: " + d.ApprovalID.String()
		mcpErr, err := json.Marshal(map[string]any{
			"code":    pendingCode,
			"message": reason,
			"data":    map[string]string{"code": "pending", "approval_id": d.ApprovalID.String()},
		})
		if err != nil {
			return nil, err
		}
		return refused(denied(reason, mcpErr)), nil
	default:
		// A deny, or a result the contract doesn't have, which is a deny.
		reason := d.Reason
		if reason == "" {
			reason = deniedReason
		}
		return refused(denied(reason, nil)), nil
	}
}

// toolName reads an object's "name" member as an MCP client reads it: the
// exact key, case-sensitive, the last one winning. Go's struct decoding
// matches keys case-insensitively, so it could read a "Name" instead.
func toolName(raw json.RawMessage) (string, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return "", err
	}
	var name string
	if v, ok := m["name"]; ok {
		if err := json.Unmarshal(v, &name); err != nil {
			return "", err
		}
	}
	return name, nil
}

// identify reads the agent and the person acted for. Two empty person values
// are no person, and one empty alone is a person Validate refuses. When a
// value is missing or isn't a string, nothing is asked, so the refusal is
// logged here, by key, never by value.
func (s *server) identify(ctx context.Context, method string, md *structpb.Struct) (policy.Principal, *policy.Principal, bool) {
	var values [4]string
	var missing []string
	for i, key := range identity {
		v, ok := md.GetFields()[key].GetKind().(*structpb.Value_StringValue)
		if !ok {
			missing = append(missing, key)
			continue
		}
		values[i] = v.StringValue
	}
	if len(missing) > 0 {
		s.log.LogAttrs(ctx, slog.LevelWarn, "extmcp.refused",
			slog.String("method", method), slog.Any("keys", missing))
		return policy.Principal{}, nil, false
	}
	agent := policy.Principal{Type: policy.PrincipalAgent, Issuer: values[0], Subject: values[1]}
	if values[2] == "" && values[3] == "" {
		return agent, nil, true
	}
	return agent, &policy.Principal{Type: policy.PrincipalPerson, Issuer: values[2], Subject: values[3]}, true
}

// connector is the one target a route has (ADR-018). Zero names, or more than
// one, give "", which Validate refuses, so nothing is listed or called.
func connector(names []string) string {
	if len(names) != 1 {
		return ""
	}
	return names[0]
}

func refused(e *extmcppb.AuthorizationError) *extmcppb.McpRequestResult {
	return &extmcppb.McpRequestResult{Result: &extmcppb.McpRequestResult_Error{Error: e}}
}

func invalid(reason string) *extmcppb.AuthorizationError {
	return &extmcppb.AuthorizationError{Code: extmcppb.AuthorizationError_INVALID, Reason: reason}
}

func denied(reason string, mcpErr []byte) *extmcppb.AuthorizationError {
	return &extmcppb.AuthorizationError{Code: extmcppb.AuthorizationError_PERMISSION_DENIED, Reason: reason, McpError: mcpErr}
}
