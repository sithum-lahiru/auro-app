// Package authorizerclient calls the Authorizer's Decide over gRPC, for the
// callers outside its process: the registry for Connect, and later the hook
// (AURO-76 design.md). It converts between internal/policy and
// auro.authorizer.v1, sets a deadline on each call, and sorts what went wrong
// into what a later call can get past and what it can't.
//
// It never logs, prints or formats a DecideRequest (proto/CLAUDE.md), and its
// errors carry only the gRPC code, never the Authorizer's message.
package authorizerclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Type-B-Digital/auro/internal/generated/authorizerpb"
	"github.com/Type-B-Digital/auro/internal/policy"
)

// Deadline is how long one call may take.
const Deadline = 2 * time.Second

// ErrUnavailable marks a call a later one may get past: the Authorizer answered
// UNAVAILABLE, DEADLINE_EXCEEDED or RESOURCE_EXHAUSTED, or couldn't be reached.
// Any other code, INVALID_ARGUMENT included, wraps neither this nor
// policy.ErrInvalid, which is only this side's refusal before sending: the two
// sides disagree about the contract, and retrying won't fix that.
var ErrUnavailable = errors.New("authorizerclient: the Authorizer is unavailable")

// ErrBadAnswer marks an answer of OK that can't be read: no decision_id, or an
// id that isn't a UUID. The Authorizer has probably recorded a decision, so a
// retry may record a second. So may a retry after a missed deadline, which
// wraps ErrUnavailable: only policy.ErrInvalid is sure to have recorded nothing.
var ErrBadAnswer = errors.New("authorizerclient: the Authorizer's answer can't be read")

// Client is one connection to the Authorizer. It's safe for concurrent use.
type Client struct {
	conn     *grpc.ClientConn
	rpc      authorizerpb.AuthorizerServiceClient
	deadline time.Duration
}

// Dial makes a client for the Authorizer at addr, a host and port inside the
// deployment, over plain gRPC. It doesn't connect until the first call, so an
// Authorizer that's down doesn't stop the caller from starting.
func Dial(addr string) (*Client, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("authorizerclient: %w", err)
	}
	return &Client{conn: conn, rpc: authorizerpb.NewAuthorizerServiceClient(conn), deadline: Deadline}, nil
}

func (c *Client) Close() error { return c.conn.Close() }

// Decide asks the Authorizer, as the package policy doc describes. A request
// that fails Validate, or that comes from the gateway, is never sent, and its
// error wraps policy.ErrInvalid. A cancelled ctx gives context.Canceled, and a
// passed deadline, ctx's or Deadline, gives ErrUnavailable. On any error the
// decision is a deny with no ID, whose reason code is invalid_request when the
// error wraps policy.ErrInvalid, and unavailable otherwise.
func (c *Client) Decide(ctx context.Context, r policy.Request) (policy.Decision, error) {
	if err := r.Validate(); err != nil {
		return failed(err)
	}
	if r.EntryPoint == policy.EntryPointGateway { // its approval token stays in-process
		return failed(fmt.Errorf("%w: entry_point gateway doesn't call over gRPC", policy.ErrInvalid))
	}
	req, err := toProto(r)
	if err != nil {
		return failed(err)
	}
	call, cancel := context.WithTimeout(ctx, c.deadline)
	defer cancel()
	resp, err := c.rpc.Decide(call, req)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			// The caller gave up, which says nothing about the Authorizer.
			return failed(fmt.Errorf("authorizerclient: %w", ctx.Err()))
		}
		return failed(classify(err))
	}
	d, err := fromProto(resp)
	if err != nil {
		return failed(err)
	}
	return d, nil
}

// classify wraps a failed call's code, and never the Authorizer's message.
func classify(err error) error {
	code := status.Code(err)
	switch code {
	case codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted:
		return fmt.Errorf("%w: the Authorizer answered %s", ErrUnavailable, code)
	}
	return fmt.Errorf("authorizerclient: the Authorizer answered %s", code)
}

func failed(err error) (policy.Decision, error) {
	code := policy.ReasonUnavailable
	if errors.Is(err, policy.ErrInvalid) {
		code = policy.ReasonInvalidRequest
	}
	return policy.Decision{Result: policy.ResultDeny, ReasonCode: code}, err
}

// toEnum is the proto value whose name is prefix and v in upper case. The
// policy package's mirror test keeps every Go value one of those names, and
// Validate has refused anything else, so a miss is UNSPECIFIED.
func toEnum[E ~int32, S ~string](values map[string]int32, prefix string, v S) E {
	return E(values[prefix+strings.ToUpper(string(v))])
}

// fromEnum is toEnum's inverse: UNSPECIFIED, or a number this build lacks, is "".
func fromEnum[S ~string, E ~int32](names map[int32]string, prefix string, e E) S {
	if e == 0 {
		return ""
	}
	return S(strings.ToLower(strings.TrimPrefix(names[int32(e)], prefix)))
}

func toProto(r policy.Request) (*authorizerpb.DecideRequest, error) {
	req := &authorizerpb.DecideRequest{
		EntryPoint:     toEnum[authorizerpb.EntryPoint](authorizerpb.EntryPoint_value, "ENTRY_POINT_", r.EntryPoint),
		Kind:           toEnum[authorizerpb.Kind](authorizerpb.Kind_value, "KIND_", r.Kind),
		Identification: toEnum[authorizerpb.Identification](authorizerpb.Identification_value, "IDENTIFICATION_", r.Identification),
		Actor:          principal(r.Actor),
		Action:         toEnum[authorizerpb.Action](authorizerpb.Action_value, "ACTION_", r.Action),
		Purpose:        r.Purpose,
		// No approval token or group claims: only the gateway has them.
		Refs:    r.Refs,
		TraceId: r.TraceID,
	}
	if r.OnBehalfOf != nil {
		req.OnBehalfOf = principal(*r.OnBehalfOf)
	}
	if res := r.Resource; res != nil {
		req.Resource = &authorizerpb.Resource{Type: toEnum[authorizerpb.ResourceType](authorizerpb.ResourceType_value, "RESOURCE_TYPE_", res.Type)}
		if res.Key != "" {
			req.Resource.Ref = &authorizerpb.Resource_Key{Key: res.Key}
		} else {
			req.Resource.Ref = &authorizerpb.Resource_Tool{Tool: &authorizerpb.Tool{Connector: res.Tool.Connector, Name: res.Tool.Name}}
		}
	}
	for _, c := range r.DataClasses {
		req.DataClasses = append(req.DataClasses, toEnum[authorizerpb.DataClass](authorizerpb.DataClass_value, "DATA_CLASS_", c))
	}
	for _, l := range r.Labels {
		req.Labels = append(req.Labels, &authorizerpb.Label{Vendor: l.Vendor, Account: l.Account, Id: l.ID})
	}
	if len(r.Findings) > 0 {
		// Through JSON, which Validate has already checked it is, because
		// structpb.NewStruct refuses typed slices such as []string.
		b, err := json.Marshal(r.Findings)
		if err != nil {
			return nil, fmt.Errorf("authorizerclient: encode the findings: %w", err)
		}
		req.Findings = &structpb.Struct{}
		if err := req.Findings.UnmarshalJSON(b); err != nil {
			return nil, fmt.Errorf("authorizerclient: encode the findings: %w", err)
		}
	}
	if r.InteractionID != uuid.Nil {
		req.InteractionId = r.InteractionID.String()
	}
	if r.SupersedesID != uuid.Nil {
		req.SupersedesId = r.SupersedesID.String()
	}
	return req, nil
}

func principal(p policy.Principal) *authorizerpb.Principal {
	return &authorizerpb.Principal{
		Type:    toEnum[authorizerpb.PrincipalType](authorizerpb.PrincipalType_value, "PRINCIPAL_TYPE_", p.Type),
		Issuer:  p.Issuer,
		Subject: p.Subject,
	}
}

// fromProto reads the answer. A missing, nil or malformed id wraps ErrBadAnswer.
func fromProto(resp *authorizerpb.DecideResponse) (policy.Decision, error) {
	d := policy.Decision{
		Result:     fromEnum[policy.Result](authorizerpb.Result_name, "RESULT_", resp.GetResult()),
		Reason:     resp.GetReason(),
		ReasonCode: resp.GetReasonCode(),
		RoutedTo:   resp.GetRoutedTo(),
	}
	if w := resp.GetWinning(); w != nil {
		d.Winning = match(w)
	}
	for _, m := range resp.GetMatched() {
		d.Matched = append(d.Matched, match(m))
	}
	var err error
	if d.ID, err = id("decision_id", resp.GetDecisionId()); err != nil {
		return policy.Decision{}, err
	}
	if d.ID == uuid.Nil {
		return policy.Decision{}, fmt.Errorf("%w: it has no decision_id", ErrBadAnswer)
	}
	if d.ApprovalID, err = id("approval_id", resp.GetApprovalId()); err != nil {
		return policy.Decision{}, err
	}
	if d.ApplyID, err = id("apply_id", resp.GetApplyId()); err != nil {
		return policy.Decision{}, err
	}
	return d, nil
}

// id reads an optional UUID from the answer, and uuid.Nil for "".
func id(field, text string) (uuid.UUID, error) {
	if text == "" {
		return uuid.Nil, nil
	}
	v, err := uuid.Parse(text)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: its %s isn't a UUID", ErrBadAnswer, field)
	}
	return v, nil
}

func match(m *authorizerpb.Match) policy.Match {
	return policy.Match{
		Rule:       m.GetRule(),
		Policy:     m.GetPolicy(),
		Effect:     fromEnum[policy.Effect](authorizerpb.Effect_name, "EFFECT_", m.GetEffect()),
		OnBehalfOf: m.GetOnBehalfOf(),
	}
}
