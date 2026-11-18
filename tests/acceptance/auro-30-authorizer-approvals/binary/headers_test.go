//go:build acceptance

package authorizerbinary

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	corev3 "github.com/envoyproxy/go-control-plane/envoy/config/core/v3"
	authv3 "github.com/envoyproxy/go-control-plane/envoy/service/auth/v3"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/structpb"
)

// approvalCanary is the token AURO-8's scenario sends, which names no approval.
const approvalCanary = "token-canary-5e1d"

// chatPath is where the say-hello request goes: OpenAI's Chat Completions.
const chatPath = "/v1/chat/completions"

// gatewayHost is the host the gateway's model port answers as on the local
// stack. Nothing reads it but the adapter.
const gatewayHost = "agentgateway:4000"

// caller is an issuer and subject as the gateway passes them, from the token.
type caller struct{ issuer, subject string }

// intakeAgent is the seed's intake agent as the gateway names it from its
// token: the one oidc identity the seed gives the principal keyed intake-agent.
func (e *env) intakeAgent(t *testing.T) caller {
	t.Helper()
	rows := jsonRows(t, e.db, `
		SELECT to_jsonb(i)::text FROM registry.principal_identity i
		JOIN registry.principal p ON p.id = i.principal_id
		WHERE p.key = 'intake-agent' AND i.kind = 'oidc'`)
	if len(rows) != 1 {
		t.Fatalf("the seed gives intake-agent %d oidc identities, want 1", len(rows))
	}
	return caller{issuer: stringAt(rows[0], "issuer"), subject: stringAt(rows[0], "subject")}
}

// sayHello is AURO-8's say-hello request's body: one user message, "Say hello".
func sayHello(t *testing.T, model string) []byte {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"model":    model,
		"messages": []any{map[string]any{"role": "user", "content": "Say hello"}},
	})
	if err != nil {
		t.Fatalf("encode the say-hello body: %v", err)
	}
	return body
}

// modelCall is the CheckRequest the gateway sends for a Chat Completions call
// from the agent with no person (AURO-18's design.md, "The gateway's check"):
// the four identity values as strings under filter_metadata["auro"], the
// person's two empty, the request's headers with extra added, and its body. The
// headers and the body are each set in both of the forms Envoy's
// AttributeContext has for them, so the call reads the same whichever form the
// adapter takes.
func modelCall(t *testing.T, from caller, body []byte, extra map[string]string) *authv3.CheckRequest {
	t.Helper()
	auro, err := structpb.NewStruct(map[string]any{
		"auro_issuer":      from.issuer,
		"auro_subject":     from.subject,
		"auro_obo_issuer":  "",
		"auro_obo_subject": "",
	})
	if err != nil {
		t.Fatalf("build the identity values: %v", err)
	}
	headers := map[string]string{
		":authority":     gatewayHost,
		":method":        http.MethodPost,
		":path":          chatPath,
		":scheme":        "http",
		"content-type":   "application/json",
		"content-length": strconv.Itoa(len(body)),
	}
	maps.Copy(headers, extra)
	headerMap := &corev3.HeaderMap{}
	for _, name := range slices.Sorted(maps.Keys(headers)) {
		headerMap.Headers = append(headerMap.Headers, &corev3.HeaderValue{
			Key:      name,
			Value:    headers[name],
			RawValue: []byte(headers[name]),
		})
	}
	return &authv3.CheckRequest{
		Attributes: &authv3.AttributeContext{
			Request: &authv3.AttributeContext_Request{
				Http: &authv3.AttributeContext_HttpRequest{
					Method:    http.MethodPost,
					Path:      chatPath,
					Host:      gatewayHost,
					Scheme:    "http",
					Protocol:  "HTTP/1.1",
					Headers:   headers,
					HeaderMap: headerMap,
					Body:      string(body),
					RawBody:   body,
					Size:      int64(len(body)),
				},
			},
			MetadataContext: &corev3.Metadata{FilterMetadata: map[string]*structpb.Struct{"auro": auro}},
		},
	}
}

// check calls envoy.service.auth.v3.Authorization/Check once. AURO-18's adapter
// never answers a decision with a gRPC error, so one stops the test.
func (a *authorizer) check(t *testing.T, req *authv3.CheckRequest) *authv3.CheckResponse {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), callWait)
	defer cancel()
	resp, err := authv3.NewAuthorizationClient(a.conn).Check(ctx, req)
	if err != nil {
		t.Fatalf("Check returned a gRPC error, want an answer: %v\n%s", err, a.tail())
	}
	return resp
}

// allowed reports whether resp lets the call through to the model.
func allowed(resp *authv3.CheckResponse) bool {
	return resp.GetStatus().GetCode() == int32(codes.OK) && resp.GetOkResponse() != nil
}

// errorCode is error.code in a denied response's body, or "" when there's none.
func errorCode(body string) string {
	var decoded struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(body), &decoded) != nil {
		return ""
	}
	return decoded.Error.Code
}

// ready waits up to 20 s for Check to allow the say-hello call for model-x from
// the intake agent, as AURO-8's stack waits before its scenarios, so a cold
// connection pool can't make the first call outlast the adapter's 450 ms.
func (a *authorizer) ready(t *testing.T, agent caller) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		resp := a.check(t, modelCall(t, agent, sayHello(t, "model-x"), nil))
		if allowed(resp) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("after 20 s Check still answered the say-hello call for model-x with status %d and body %s, so it never allowed it:\n%s",
				resp.GetStatus().GetCode(), resp.GetDeniedResponse().GetBody(), a.tail())
		}
		time.Sleep(time.Second)
	}
}

// Requirement: Auro's headers never reach a model.
func TestAurosHeadersNeverReachAModel(t *testing.T) {
	e := newSeededEnv(t)
	a := e.start(t)
	agent := e.intakeAgent(t)
	a.ready(t, agent)

	t.Run("the caller's declarations", func(t *testing.T) {
		resp := a.check(t, modelCall(t, agent, sayHello(t, "model-x"), map[string]string{
			"x-auro-data-classes": "internal",
			"x-auro-purpose":      "case_intake",
		}))
		// The scenario's call is an allowed one.
		if !allowed(resp) {
			t.Fatalf("Check answered status %d with body %s, want the allow the scenario's call gets",
				resp.GetStatus().GetCode(), resp.GetDeniedResponse().GetBody())
		}
		removed := []string{}
		for _, name := range resp.GetOkResponse().GetHeadersToRemove() {
			removed = append(removed, strings.ToLower(name))
		}
		for _, name := range []string{"x-auro-data-classes", "x-auro-purpose"} {
			if !slices.Contains(removed, name) {
				t.Errorf("the allow's headers_to_remove is %q, want it to name %s, so the stub upstream never receives it", removed, name)
			}
		}
	})

	t.Run("an approval token, before approvals exist", func(t *testing.T) {
		resp := a.check(t, modelCall(t, agent, sayHello(t, "model-x"), map[string]string{
			"x-auro-approval-token": approvalCanary,
		}))
		if allowed(resp) {
			t.Fatalf("Check allowed the call, so the stub upstream would receive it; want HTTP 403 with error.code approval_invalid")
		}
		denied := resp.GetDeniedResponse()
		if got := int32(denied.GetStatus().GetCode()); got != http.StatusForbidden {
			t.Errorf("the denied response's HTTP status is %d, want %d", got, http.StatusForbidden)
		}
		if got := errorCode(denied.GetBody()); got != "approval_invalid" {
			t.Errorf("the body's error.code is %q, want approval_invalid:\n%s", got, denied.GetBody())
		}
	})
}
