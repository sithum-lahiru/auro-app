// Package extauthz serves envoy.service.auth.v3.Authorization for the
// gateway's model routes (ADR-018): it builds one gateway request from each
// call, asks Decide, and lets the call through only on allow. It is the only
// package that imports go-control-plane (ADR-009), and it reads identity only
// from the four values the gateway passes (design.md, decision 4).
package extauthz

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	authv3 "github.com/envoyproxy/go-control-plane/envoy/service/auth/v3"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Type-B-Digital/auro/internal/policy"
)

// Decider is the contract's Decide, as this package uses it.
type Decider interface {
	Decide(ctx context.Context, r policy.Request) (policy.Decision, error)
}

// deadline is how long Check gives a call to be decided (decision 14). The
// gateway waits 500 ms, which leaves the answer 50 ms to reach it.
const deadline = 450 * time.Millisecond

// The headers a caller declares with (decision 6).
const (
	headerDataClasses   = "x-auro-data-classes"
	headerPurpose       = "x-auro-purpose"
	headerApprovalToken = "x-auro-approval-token"
)

// namespace is where the gateway puts the four identity values, by these
// names, from the verified token.
const namespace = "auro"

var identity = [4]string{"auro_issuer", "auro_subject", "auro_obo_issuer", "auro_obo_subject"}

// Register serves envoy.service.auth.v3.Authorization on s, deciding through
// d. A call refused before d sees it is logged through slog's default logger,
// which cmd/authorizer sets.
func Register(s grpc.ServiceRegistrar, d Decider) {
	authv3.RegisterAuthorizationServer(s, &server{d: d})
}

type server struct {
	authv3.UnimplementedAuthorizationServer
	d Decider
}

// Check decides one model call. It never returns a gRPC error for a decision:
// a call that isn't allowed is blocked with HTTP 403 and a body the caller
// can read (decision 7).
func (s *server) Check(ctx context.Context, in *authv3.CheckRequest) (*authv3.CheckResponse, error) {
	// Nothing says the gateway ends the call's context when it stops waiting,
	// so a slow decision ends here instead, with nothing written.
	ctx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()

	r, err := request(in)
	if err != nil {
		// Decide never sees this call, so it's logged here. The error names the
		// value that's missing, never one that arrived.
		slog.Default().LogAttrs(ctx, slog.LevelWarn, "authorizer.refused",
			slog.String("entry_point", string(policy.EntryPointGateway)), slog.String("error", err.Error()))
		return answer("", policy.Decision{}, err), nil
	}
	d, err := s.d.Decide(ctx, r)
	return answer(r.Resource.Key, d, err), nil
}

// request builds the gateway's policy.Request from one call, as design.md's
// mapping table says. Its only error is a missing identity value. Anything
// else wrong, such as a body with no model, is left to Validate, so Decide
// refuses it and logs it.
func request(in *authv3.CheckRequest) (policy.Request, error) {
	attrs := in.GetAttributes()
	values, err := identities(attrs.GetMetadataContext().GetFilterMetadata()[namespace])
	if err != nil {
		return policy.Request{}, err
	}
	h := attrs.GetRequest().GetHttp()
	headers := h.GetHeaders()
	r := policy.Request{
		EntryPoint:     policy.EntryPointGateway,
		Kind:           policy.KindDecision,
		Identification: policy.IdentificationSigned,
		Actor:          policy.Principal{Type: policy.PrincipalAgent, Issuer: values[0], Subject: values[1]},
		Action:         policy.ActionInvoke,
		Resource:       &policy.Resource{Type: policy.ResourceModel, Key: model(h)},
		DataClasses:    dataClasses(headers[headerDataClasses]),
		Purpose:        headers[headerPurpose],
		ApprovalToken:  policy.Token(headers[headerApprovalToken]),
		TraceID:        traceID(headers["traceparent"]),
	}
	// "No person" is two empty strings. One empty alone is a person Validate
	// refuses, because a dropped value must never read as acting alone.
	if values[2] != "" || values[3] != "" {
		r.OnBehalfOf = &policy.Principal{Type: policy.PrincipalPerson, Issuer: values[2], Subject: values[3]}
	}
	return r, nil
}

// identities reads the four values. Each must be there as a string, empty or
// not: the gateway drops them all when its expression fails.
func identities(st *structpb.Struct) ([4]string, error) {
	var out [4]string
	for i, name := range identity {
		v, ok := st.GetFields()[name].GetKind().(*structpb.Value_StringValue)
		if !ok {
			return out, fmt.Errorf("%w: the identity value %s is missing", policy.ErrInvalid, name)
		}
		out[i] = v.StringValue
	}
	return out, nil
}

// model is the body's top-level model, or "" when the body isn't a JSON object
// that names one. Nothing else in the body is decoded, and the body goes
// nowhere: not into the request, a log line or the answer.
func model(h interface {
	GetRawBody() []byte
	GetBody() string
}) string {
	raw := h.GetRawBody()
	if len(raw) == 0 {
		raw = []byte(h.GetBody())
	}
	var b struct {
		Model string `json:"model"`
	}
	if json.Unmarshal(raw, &b) != nil {
		return ""
	}
	return b.Model
}

// dataClasses reads a comma-separated header. Validate refuses a value that
// isn't a data class.
func dataClasses(header string) []policy.DataClass {
	var out []policy.DataClass
	for v := range strings.SplitSeq(header, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, policy.DataClass(v))
		}
	}
	return out
}

// traceID is the trace id of a W3C traceparent header, and "" when the header
// doesn't parse.
func traceID(header string) string {
	parts := strings.Split(header, "-")
	if len(parts) < 4 || (parts[0] == "00" && len(parts) != 4) {
		return ""
	}
	version, trace, parent, flags := parts[0], parts[1], parts[2], parts[3]
	if len(version) != 2 || version == "ff" || len(trace) != 32 || len(parent) != 16 || len(flags) != 2 {
		return ""
	}
	for _, p := range [...]string{version, trace, parent, flags} {
		if strings.Trim(p, "0123456789abcdef") != "" {
			return ""
		}
	}
	if strings.Trim(trace, "0") == "" || strings.Trim(parent, "0") == "" {
		return ""
	}
	return trace
}
