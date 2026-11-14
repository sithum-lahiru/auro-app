// Package authorizerrpc serves auro.authorizer.v1 (ADR-004): it turns a
// DecideRequest into a policy.Request, asks a Decider, and turns the answer
// back. It never logs or formats a message, because protobuf-go prints an
// approval token in full (proto/CLAUDE.md).
package authorizerrpc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Type-B-Digital/auro/internal/generated/authorizerpb"
	"github.com/Type-B-Digital/auro/internal/policy"
)

// Decider is the contract's Decide, as this package uses it.
type Decider interface {
	Decide(ctx context.Context, r policy.Request) (policy.Decision, error)
}

// Register serves auro.authorizer.v1.AuthorizerService on s, answering through d.
func Register(s grpc.ServiceRegistrar, d Decider) {
	pb.RegisterAuthorizerServiceServer(s, &server{d: d})
}

type server struct {
	pb.UnimplementedAuthorizerServiceServer
	d Decider
}

// Decide maps the Decider's outcome to a status. Only a refusal's own text
// reaches the caller, because it names a field and a rule, never a value.
func (s *server) Decide(ctx context.Context, in *pb.DecideRequest) (*pb.DecideResponse, error) {
	// Only the adapter inside this process may say a token was verified.
	if in.GetEntryPoint() == pb.EntryPoint_ENTRY_POINT_GATEWAY {
		return nil, status.Error(codes.InvalidArgument, "the gateway doesn't call over gRPC")
	}
	r, err := request(in)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	d, err := s.d.Decide(ctx, r)
	switch {
	case errors.Is(err, policy.ErrInvalid):
		return nil, status.Error(codes.InvalidArgument, err.Error())
	case err != nil:
		return nil, status.Error(codes.Unavailable, "the Authorizer can't decide right now")
	}
	return response(d), nil
}

// Interceptor logs each call's method, status and duration, and nothing from
// its message. A handler that panics answers INTERNAL, so one request can't
// stop the server.
func Interceptor(log *slog.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		start := time.Now()
		defer func() {
			level, attrs := slog.LevelInfo, []slog.Attr{slog.String("method", info.FullMethod)}
			if p := recover(); p != nil {
				resp, err = nil, status.Error(codes.Internal, "internal error")
				// The stack names code. The panic's value might hold what the
				// request did, so it stays out.
				level, attrs = slog.LevelError, append(attrs, slog.String("stack", string(debug.Stack())))
			}
			attrs = append(attrs, slog.String("status", status.Code(err).String()),
				slog.Int64("duration_ms", time.Since(start).Milliseconds()))
			log.LogAttrs(ctx, level, "authorizer.rpc", attrs...)
		}()
		return handler(ctx, req)
	}
}

// word is an enum value as internal/policy spells it: its proto name without
// the prefix, in lower case, which policy's mirror test pins. UNSPECIFIED, and
// a number the contract doesn't have, are "", which Validate refuses.
func word[E ~int32](names map[int32]string, prefix string, e E) string {
	if e == 0 {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(names[int32(e)], prefix))
}

// number is the enum value for a word of policy's, and UNSPECIFIED for a word
// the contract doesn't have.
func number[E ~int32](values map[string]int32, prefix, word string) E {
	return E(values[prefix+strings.ToUpper(word)])
}

func request(in *pb.DecideRequest) (policy.Request, error) {
	r := policy.Request{
		EntryPoint:     policy.EntryPoint(word(pb.EntryPoint_name, "ENTRY_POINT_", in.GetEntryPoint())),
		Kind:           policy.Kind(word(pb.Kind_name, "KIND_", in.GetKind())),
		Identification: policy.Identification(word(pb.Identification_name, "IDENTIFICATION_", in.GetIdentification())),
		Actor:          principal(in.GetActor()),
		Action:         policy.Action(word(pb.Action_name, "ACTION_", in.GetAction())),
		Purpose:        in.GetPurpose(),
		ApprovalToken:  policy.Token(in.GetApprovalToken()),
		Refs:           in.GetRefs(),
		TraceID:        in.GetTraceId(),
	}
	if p := in.GetOnBehalfOf(); p != nil {
		person := principal(p)
		r.OnBehalfOf = &person
	}
	if res := in.GetResource(); res != nil {
		r.Resource = &policy.Resource{
			Type: policy.ResourceType(word(pb.ResourceType_name, "RESOURCE_TYPE_", res.GetType())),
			Key:  res.GetKey(),
			Tool: policy.Tool{Connector: res.GetTool().GetConnector(), Name: res.GetTool().GetName()},
		}
	}
	for _, c := range in.GetDataClasses() {
		r.DataClasses = append(r.DataClasses, policy.DataClass(word(pb.DataClass_name, "DATA_CLASS_", c)))
	}
	for _, l := range in.GetLabels() {
		r.Labels = append(r.Labels, policy.Label{Vendor: l.GetVendor(), Account: l.GetAccount(), ID: l.GetId()})
	}
	if f := in.GetFindings(); f != nil {
		r.Findings = f.AsMap()
	}
	var err error
	if r.InteractionID, err = id("interaction_id", in.GetInteractionId()); err != nil {
		return policy.Request{}, err
	}
	if r.SupersedesID, err = id("supersedes_id", in.GetSupersedesId()); err != nil {
		return policy.Request{}, err
	}
	return r, nil
}

func principal(p *pb.Principal) policy.Principal {
	return policy.Principal{
		Type:    policy.PrincipalType(word(pb.PrincipalType_name, "PRINCIPAL_TYPE_", p.GetType())),
		Issuer:  p.GetIssuer(),
		Subject: p.GetSubject(),
		// Present but empty means the token puts the actor in no group.
		GroupClaims:    p.GetGroupClaims().GetValues(),
		HasGroupClaims: p.GetGroupClaims() != nil,
	}
}

// id reads an optional UUID. Its error is Validate's kind: it names the field
// and the rule, never the value.
func id(field, s string) (uuid.UUID, error) {
	if s == "" {
		return uuid.Nil, nil
	}
	u, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: %s isn't a UUID", policy.ErrInvalid, field)
	}
	return u, nil
}

// response turns an answer into the contract's. A result that isn't allow, deny
// or pending goes out as RESULT_UNSPECIFIED, which the contract makes a deny.
func response(d policy.Decision) *pb.DecideResponse {
	out := &pb.DecideResponse{
		DecisionId: text(d.ID),
		Result:     number[pb.Result](pb.Result_value, "RESULT_", string(d.Result)),
		Reason:     d.Reason,
		ReasonCode: d.ReasonCode,
		ApprovalId: text(d.ApprovalID),
		RoutedTo:   d.RoutedTo,
		ApplyId:    text(d.ApplyID),
	}
	if d.Winning != (policy.Match{}) {
		out.Winning = match(d.Winning)
	}
	for _, m := range d.Matched {
		out.Matched = append(out.Matched, match(m))
	}
	return out
}

func match(m policy.Match) *pb.Match {
	return &pb.Match{
		Rule: m.Rule, Policy: m.Policy, OnBehalfOf: m.OnBehalfOf,
		Effect: number[pb.Effect](pb.Effect_value, "EFFECT_", string(m.Effect)),
	}
}

// text is an id as the contract carries it, and "" for one that isn't set.
func text(u uuid.UUID) string {
	if u == uuid.Nil {
		return ""
	}
	return u.String()
}
