package extauthz

import (
	"encoding/json"
	"errors"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	authv3 "github.com/envoyproxy/go-control-plane/envoy/service/auth/v3"
	typev3 "github.com/envoyproxy/go-control-plane/envoy/type/v3"
	"github.com/google/uuid"
	rpcstatus "google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Type-B-Digital/auro/internal/policy"
)

// unavailableMessage is what a caller reads when nothing could be decided.
const unavailableMessage = "Auro can't decide right now, so the call is blocked."

// problem is the 403's body, in the OpenAI style that SDKs show as the error
// (decision 7). It holds no request value.
type problem struct {
	Message    string `json:"message"`
	Type       string `json:"type"`
	Code       string `json:"code"`
	DecisionID string `json:"decision_id,omitempty"`
	ApprovalID string `json:"approval_id,omitempty"`
}

// answer is design.md's table: only an allow lets the call through, to the
// model the decision names. key is the model the call asked for.
func answer(key string, d policy.Decision, err error) *authv3.CheckResponse {
	switch {
	case err != nil:
		// Nothing was decided, so there's no decision to name.
		p := problem{Message: unavailableMessage, Type: "auro_unavailable", Code: policy.ReasonUnavailable}
		if errors.Is(err, policy.ErrInvalid) {
			// A refusal names a field and a rule, never a value.
			p.Message, p.Code = err.Error(), policy.ReasonInvalidRequest
		}
		return blocked("deny", p)
	case d.Result == policy.ResultAllow:
		route := d.RoutedTo
		if route == "" {
			route = key
		}
		return allowed(route, d.ID)
	case d.Result == policy.ResultPending:
		return blocked("pending", problem{
			Message: d.Reason, Type: "auro_pending", Code: d.ReasonCode, DecisionID: text(d.ID), ApprovalID: text(d.ApprovalID),
		})
	default:
		// A deny, or a result the contract doesn't have, which is a deny.
		return blocked("deny", problem{Message: d.Reason, Type: "auro_denied", Code: d.ReasonCode, DecisionID: text(d.ID)})
	}
}

// allowed lets the call through to route, a registry key the gateway's
// targets are named by (decision 5). The gateway removes the three headers a
// caller declares with, so no model sees them, the approval token included.
// The decision's id goes back with the gateway's report of the response
// (AURO-336). The gateway keeps this metadata in its CEL context, so neither
// a provider nor the caller sees it.
func allowed(route string, id uuid.UUID) *authv3.CheckResponse {
	return &authv3.CheckResponse{
		Status: &rpcstatus.Status{Code: int32(codes.OK)},
		HttpResponse: &authv3.CheckResponse_OkResponse{OkResponse: &authv3.OkHttpResponse{
			HeadersToRemove: []string{headerDataClasses, headerPurpose, headerApprovalToken},
		}},
		DynamicMetadata: &structpb.Struct{Fields: map[string]*structpb.Value{
			"route":       structpb.NewStringValue(route),
			"decision_id": structpb.NewStringValue(id.String()),
		}},
	}
}

// blocked stops the call with HTTP 403. The gateway sends the client the
// status, headers and body as they are here.
func blocked(decision string, p problem) *authv3.CheckResponse {
	// A struct of strings always marshals.
	body, _ := json.Marshal(map[string]problem{"error": p})
	headers := []*corev3.HeaderValueOption{header("content-type", "application/json"), header("x-auro-decision", decision)}
	if p.Code != "" {
		headers = append(headers, header("x-auro-reason-code", p.Code))
	}
	if p.ApprovalID != "" {
		headers = append(headers, header("x-auro-approval-id", p.ApprovalID))
	}
	return &authv3.CheckResponse{
		Status: &rpcstatus.Status{Code: int32(codes.PermissionDenied)},
		HttpResponse: &authv3.CheckResponse_DeniedResponse{DeniedResponse: &authv3.DeniedHttpResponse{
			Status:  &typev3.HttpStatus{Code: typev3.StatusCode_Forbidden},
			Headers: headers,
			Body:    string(body),
		}},
	}
}

func header(k, v string) *corev3.HeaderValueOption {
	return &corev3.HeaderValueOption{Header: &corev3.HeaderValue{Key: k, Value: v}}
}

// text is an id as the answer carries it, and "" for one that isn't set.
func text(u uuid.UUID) string {
	if u == uuid.Nil {
		return ""
	}
	return u.String()
}
