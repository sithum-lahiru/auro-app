package extmcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"reflect"
	"strings"
	"sync"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Type-B-Digital/auro/internal/extmcp"
	"github.com/Type-B-Digital/auro/internal/generated/extmcppb"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/policy/policytest"
	"github.com/Type-B-Digital/auro/internal/toolaccess"
)

const issuer = "https://idp.northwind.example"

var (
	agent      = policy.Principal{Type: policy.PrincipalAgent, Issuer: issuer, Subject: "intake-agent"}
	caseworker = policy.Principal{Type: policy.PrincipalPerson, Issuer: issuer, Subject: "caseworker-17"}
	searchRaw  = `{"name":"search_cases","description":"Find cases","inputSchema":{"type":"object"},"x-extra":1}`
	updateRaw  = `{"name":"update_case","description":"Change a case","inputSchema":{"type":"object"}}`
	listResult = `{"tools":[` + searchRaw + `,` + updateRaw + `],"nextCursor":"page-2","_meta":{"k":"v"}}`
)

// logs is a concurrency-safe buffer for one test's JSON log lines.
type logs struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logs) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *logs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

func (l *logs) lines() []map[string]any {
	var out []map[string]any
	for line := range strings.Lines(l.String()) {
		var m map[string]any
		_ = json.Unmarshal([]byte(line), &m)
		out = append(out, m)
	}
	return out
}

// start serves ExtMcp over an in-process connection, deciding through f.
func start(t *testing.T, f *policytest.Fake) (extmcppb.ExtMcpClient, *logs) {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	s := grpc.NewServer()
	l := &logs{}
	// No time, so a check that a value isn't logged can't match a timestamp.
	noTime := &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		if a.Key == slog.TimeKey {
			return slog.Attr{}
		}
		return a
	}}
	extmcp.Register(s, toolaccess.New(f), slog.New(slog.NewJSONHandler(l, noTime)))
	go func() { _ = s.Serve(lis) }()
	t.Cleanup(s.Stop)
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return extmcppb.NewExtMcpClient(conn), l
}

// metadata is the spec's default metadata_context, with changes: a nil value
// removes the key.
func metadata(t *testing.T, changes map[string]any) *structpb.Struct {
	t.Helper()
	m := map[string]any{"auro_issuer": issuer, "auro_subject": "intake-agent", "auro_obo_issuer": "", "auro_obo_subject": ""}
	for k, v := range changes {
		if v == nil {
			delete(m, k)
		} else {
			m[k] = v
		}
	}
	st, err := structpb.NewStruct(m)
	if err != nil {
		t.Fatalf("metadata: %v", err)
	}
	return st
}

// answers allows or pends tools by name, and denies the rest.
func answers(results map[string]policy.Result) func(policy.Request) policy.Decision {
	return func(r policy.Request) policy.Decision {
		if res, ok := results[r.Resource.Tool.Name]; ok {
			return policy.Decision{Result: res}
		}
		return policy.Decision{Result: policy.ResultDeny, Reason: "No rule allows this", ReasonCode: policy.ReasonNoPermit}
	}
}

func list(t *testing.T, c extmcppb.ExtMcpClient, md *structpb.Struct, services ...string) *extmcppb.McpResponseResult {
	t.Helper()
	if services == nil {
		services = []string{"case-system"}
	}
	out, err := c.CheckResponse(t.Context(), &extmcppb.McpResponse{
		ServiceNames: services, Method: "tools/list", MetadataContext: md, McpResponse: []byte(listResult),
	})
	if err != nil {
		t.Fatalf("CheckResponse: %v", err)
	}
	return out
}

// names is the tool names of a mutated list, failing on anything else.
func names(t *testing.T, out *extmcppb.McpResponseResult) []string {
	t.Helper()
	var r struct{ Tools []struct{ Name string } }
	if err := json.Unmarshal(out.GetMutated(), &r); err != nil || out.GetMutated() == nil {
		t.Fatalf("result = %v, want a mutated list", out)
	}
	n := []string{}
	for _, tool := range r.Tools {
		n = append(n, tool.Name)
	}
	return n
}

func code(out interface {
	GetError() *extmcppb.AuthorizationError
}) extmcppb.AuthorizationError_Code {
	if out.GetError() == nil {
		return -1
	}
	return out.GetError().GetCode()
}

// refusedOnce checks one WARN extmcp.refused line naming method and key.
func refusedOnce(t *testing.T, l *logs, method, key string) {
	t.Helper()
	got := l.lines()
	if len(got) != 1 || got[0]["level"] != "WARN" || got[0]["msg"] != "extmcp.refused" || got[0]["method"] != method {
		t.Fatalf("logs = %v, want one WARN extmcp.refused line for %s", got, method)
	}
	if keys, _ := got[0]["keys"].([]any); len(keys) != 1 || keys[0] != key {
		t.Errorf("keys = %v, want [%s]", got[0]["keys"], key)
	}
}

func TestList(t *testing.T) {
	allowSearch := answers(map[string]policy.Result{"search_cases": policy.ResultAllow})

	t.Run("some tools are permitted", func(t *testing.T) {
		c, _ := start(t, &policytest.Fake{Answer: allowSearch})
		var r map[string]json.RawMessage
		if err := json.Unmarshal(list(t, c, metadata(t, nil)).GetMutated(), &r); err != nil {
			t.Fatalf("mutated isn't JSON: %v", err)
		}
		if got := string(r["tools"]); got != "["+searchRaw+"]" {
			t.Errorf("tools = %s, want only search_cases as it came", got)
		}
		if string(r["nextCursor"]) != `"page-2"` || string(r["_meta"]) != `{"k":"v"}` {
			t.Errorf("result = %v, want nextCursor and _meta unchanged", r)
		}
	})

	t.Run("Preview is asked with the tool and the agent, and listing never decides", func(t *testing.T) {
		f := &policytest.Fake{Answer: allowSearch}
		c, _ := start(t, f)
		list(t, c, metadata(t, nil))
		p := f.Previews()
		if len(p) != 2 || !reflect.DeepEqual(p[0].Actor, agent) || p[0].OnBehalfOf != nil || p[0].Resource.Tool != (policy.Tool{Connector: "case-system", Name: "search_cases"}) {
			t.Errorf("Previews() = %+v, want search_cases then update_case for the agent alone", p)
		}
		if len(f.Requests()) != 0 {
			t.Errorf("Decide was called on a list")
		}
	})

	t.Run("a tool that needs approval is listed", func(t *testing.T) {
		c, _ := start(t, &policytest.Fake{Answer: answers(map[string]policy.Result{"update_case": policy.ResultPending})})
		if got := names(t, list(t, c, metadata(t, nil))); !reflect.DeepEqual(got, []string{"update_case"}) {
			t.Errorf("tools = %v, want [update_case]", got)
		}
	})

	denied := []struct {
		name, tool, code string
		want             []string
	}{
		{"a forbidden tool is listed", "send_case_file", policy.ReasonForbidden, []string{"search_cases", "send_case_file"}},
		{"an unknown tool is hidden", "export_cases", policy.ReasonUnknownResource, []string{"search_cases"}},
	}
	for _, tc := range denied {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := start(t, &policytest.Fake{Answer: func(r policy.Request) policy.Decision {
				if r.Resource.Tool.Name == tc.tool {
					return policy.Decision{Result: policy.ResultDeny, ReasonCode: tc.code}
				}
				return allowSearch(r)
			}})
			out, err := c.CheckResponse(t.Context(), &extmcppb.McpResponse{
				ServiceNames: []string{"case-system"}, Method: "tools/list", MetadataContext: metadata(t, nil),
				McpResponse: []byte(`{"tools":[` + searchRaw + `,{"name":"` + tc.tool + `"}]}`),
			})
			if err != nil {
				t.Fatalf("CheckResponse: %v", err)
			}
			if got := names(t, out); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("tools = %v, want %v", got, tc.want)
			}
		})
	}

	t.Run("an agent acting for a person", func(t *testing.T) {
		f := &policytest.Fake{Answer: allowSearch}
		c, _ := start(t, f)
		list(t, c, metadata(t, map[string]any{"auro_obo_issuer": issuer, "auro_obo_subject": "caseworker-17"}))
		if p := f.Previews(); len(p) == 0 || p[0].OnBehalfOf == nil || !reflect.DeepEqual(*p[0].OnBehalfOf, caseworker) {
			t.Errorf("OnBehalfOf = %+v, want the caseworker", p)
		}
	})

	t.Run("Preview fails for one tool", func(t *testing.T) {
		c, _ := start(t, &policytest.Fake{
			Answer: answers(map[string]policy.Result{"search_cases": policy.ResultAllow, "update_case": policy.ResultAllow}),
			Fail: func(r policy.Request) error {
				if r.Resource.Tool.Name == "update_case" {
					return errors.New("evaluator unavailable")
				}
				return nil
			},
		})
		if got := names(t, list(t, c, metadata(t, nil))); !reflect.DeepEqual(got, []string{"search_cases"}) {
			t.Errorf("tools = %v, want [search_cases]", got)
		}
	})

	hidden := []struct {
		name     string
		md       map[string]any
		services []string
	}{
		{"no actor", map[string]any{"auro_subject": ""}, nil},
		{"a half-filled person acted for", map[string]any{"auro_obo_subject": "caseworker-17"}, nil},
		{"an ambiguous target", nil, []string{"case-system", "applicant-files"}},
		{"no target", nil, []string{}},
	}
	for _, tc := range hidden {
		t.Run(tc.name, func(t *testing.T) {
			f := &policytest.Fake{Answer: allowSearch}
			c, _ := start(t, f)
			if got := names(t, list(t, c, metadata(t, tc.md), tc.services...)); len(got) != 0 {
				t.Errorf("tools = %v, want none", got)
			}
			if len(f.Previews()) != 0 {
				t.Errorf("the fake answered a preview, want none valid")
			}
		})
	}

	t.Run("no person is two empty strings", func(t *testing.T) {
		f := &policytest.Fake{Answer: allowSearch}
		c, _ := start(t, f)
		if got := names(t, list(t, c, metadata(t, nil))); !reflect.DeepEqual(got, []string{"search_cases"}) {
			t.Errorf("tools = %v, want [search_cases]", got)
		}
		if p := f.Previews(); len(p) == 0 || p[0].OnBehalfOf != nil {
			t.Errorf("OnBehalfOf = %+v, want nil", p)
		}
	})

	missing := []struct {
		name, key string
		md        map[string]any
	}{
		{"a missing value", "auro_obo_issuer", map[string]any{"auro_obo_issuer": nil}},
		{"a value that isn't a string", "auro_subject", map[string]any{"auro_subject": 17}},
	}
	for _, tc := range missing {
		t.Run(tc.name, func(t *testing.T) {
			f := &policytest.Fake{Answer: allowSearch}
			c, l := start(t, f)
			if got := names(t, list(t, c, metadata(t, tc.md))); len(got) != 0 {
				t.Errorf("tools = %v, want none", got)
			}
			if len(f.Previews()) != 0 {
				t.Errorf("Preview was called")
			}
			refusedOnce(t, l, "tools/list", tc.key)
			if s := l.String(); strings.Contains(s, "17") || strings.Contains(s, issuer) {
				t.Errorf("the log holds a value: %s", s)
			}
		})
	}

	t.Run("a malformed result", func(t *testing.T) {
		c, _ := start(t, &policytest.Fake{Answer: allowSearch})
		for _, body := range []string{`{"tools":`, `null`, `{"nextCursor":"x"}`, `{"tools":[1]}`} {
			out, err := c.CheckResponse(t.Context(), &extmcppb.McpResponse{
				ServiceNames: []string{"case-system"}, Method: "tools/list", MetadataContext: metadata(t, nil), McpResponse: []byte(body),
			})
			if err != nil || code(out) != extmcppb.AuthorizationError_INVALID {
				t.Errorf("%s: result = %v, %v, want INVALID", body, out, err)
			}
		}
	})

	t.Run("an unexpected method", func(t *testing.T) {
		c, _ := start(t, &policytest.Fake{Answer: answers(map[string]policy.Result{"search_cases": policy.ResultAllow})})
		out, err := c.CheckResponse(t.Context(), &extmcppb.McpResponse{
			ServiceNames: []string{"case-system"}, Method: "resources/list", MetadataContext: metadata(t, nil), McpResponse: []byte(listResult),
		})
		if err != nil || code(out) != extmcppb.AuthorizationError_INVALID {
			t.Errorf("result = %v, %v, want INVALID", out, err)
		}
	})

	t.Run("the name is read from the exact key", func(t *testing.T) {
		f := &policytest.Fake{Answer: answers(map[string]policy.Result{"search_cases": policy.ResultAllow})}
		c, _ := start(t, f)
		out, err := c.CheckResponse(t.Context(), &extmcppb.McpResponse{
			ServiceNames: []string{"case-system"}, Method: "tools/list", MetadataContext: metadata(t, nil),
			McpResponse: []byte(`{"tools":[{"name":"update_case","Name":"search_cases"}]}`),
		})
		if err != nil || string(out.GetMutated()) != `{"tools":[]}` {
			t.Errorf("result = %v, %v, want no tools", out, err)
		}
		if p := f.Previews(); len(p) != 1 || p[0].Resource.Tool.Name != "update_case" {
			t.Errorf("Previews() = %+v, want one, for update_case", p)
		}
	})
}
