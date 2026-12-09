package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.yaml.in/yaml/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Type-B-Digital/auro/internal/authorizer"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
	"github.com/Type-B-Digital/auro/internal/generated/extmcppb"
	"github.com/Type-B-Digital/auro/internal/policy"
)

// opened is an Approvals that finds no approval to use and opens every one it's
// asked to, so Decide keeps a pending answer pending instead of answering
// unavailable. The parity test sends no token, so Check and Consume are never
// asked, and its log runs no before step, so Open writes nothing (AURO-30).
type opened struct{}

func (opened) Check(context.Context, policy.Token, policy.Request, time.Time) (uuid.UUID, error) {
	return uuid.Nil, authorizer.ErrTokenInvalid
}
func (opened) Find(context.Context, policy.Request, time.Time) (authorizer.Fit, error) {
	return authorizer.Fit{}, nil
}
func (opened) Consume(context.Context, pgx.Tx, decisionlog.Resolved, policy.Action, uuid.UUID, uuid.UUID, time.Time) error {
	return nil
}
func (opened) Open(context.Context, pgx.Tx, decisionlog.Resolved, authorizer.Opening) error {
	return nil
}

// gatewayCase is the part of a PolicyCase this test reads from
// demo/northwind/cases.yaml.
type gatewayCase struct {
	Name        string   `yaml:"name"`
	EntryPoint  string   `yaml:"entry_point"`
	Principal   string   `yaml:"principal"`
	OnBehalfOf  string   `yaml:"on_behalf_of"`
	Action      string   `yaml:"action"`
	Resource    string   `yaml:"resource"`
	Purpose     string   `yaml:"purpose"`
	DataClasses []string `yaml:"data_classes"`
}

// AURO-107's group 3 (design.md, "Wiring, if this lands last"): Decide with no
// token and Preview give the same result, reason code, winning rule and
// routed_to on each of Northwind's gateway cases, pending ones included. Both
// read the binary's own build of the seeded registry, and each request names
// its principals by the seed's issuer and subject, and its tool by connector
// and tool name, as the gateway's do.
func TestDecideAndPreviewAgree(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	s, err := build(d.PoolAs(t, "auro_authorizer"))(t.Context())
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var h policy.Holder
	h.Swap(s)
	svc := authorizer.New(authorizer.Config{Rules: held{&h}, Log: noLog{}, Approvals: opened{}, Logger: slog.New(slog.DiscardHandler)})
	p := &policy.Previewer{Holder: &h}

	principals := map[string]policy.Principal{} // the seed's first identity for each type:key
	rows, _ := d.Pool.Query(t.Context(), `
		SELECT p.type::text, p.key, i.issuer, i.subject
		FROM registry.principal_identity i JOIN registry.principal p ON p.id = i.principal_id
		WHERE i.source = 'seeded' ORDER BY i.id`)
	var typ, key, issuer, subject string
	if _, err := pgx.ForEachRow(rows, []any{&typ, &key, &issuer, &subject}, func() error {
		if _, ok := principals[typ+":"+key]; !ok {
			principals[typ+":"+key] = policy.Principal{Type: policy.PrincipalType(typ), Issuer: issuer, Subject: subject}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	principal := func(name string) policy.Principal {
		if id, ok := principals[name]; ok {
			return id
		}
		typ, key, _ := strings.Cut(name, ":") // the shadow agent: an identity the seed doesn't hold
		return policy.Principal{Type: policy.PrincipalType(typ), Issuer: "https://unregistered.northwind.example", Subject: key}
	}
	tools := map[string]policy.Tool{}
	rows, _ = d.Pool.Query(t.Context(), `SELECT r.key, t.connector, t.tool_name FROM registry.tool t JOIN registry.resource r ON r.id = t.resource_id`)
	var connector, name string
	if _, err := pgx.ForEachRow(rows, []any{&key, &connector, &name}, func() error {
		tools["tool:"+key] = policy.Tool{Connector: connector, Name: name}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join("..", "..", "demo", "northwind", "cases.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct{ Cases []gatewayCase }
	if err := yaml.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}

	type outcome struct{ Result, ReasonCode, Rule, RoutedTo string }
	compared, pending := 0, 0
	for _, c := range file.Cases {
		if c.EntryPoint != "" && c.EntryPoint != string(policy.EntryPointGateway) {
			continue
		}
		r := policy.Request{
			EntryPoint: policy.EntryPointGateway, Kind: policy.KindDecision, Identification: policy.IdentificationSigned,
			Actor: principal(c.Principal), Action: policy.Action(c.Action), Purpose: c.Purpose,
		}
		if c.OnBehalfOf != "" {
			person := principal(c.OnBehalfOf)
			r.OnBehalfOf = &person
		}
		for _, dc := range c.DataClasses {
			r.DataClasses = append(r.DataClasses, policy.DataClass(dc))
		}
		typ, key, _ := strings.Cut(c.Resource, ":")
		r.Resource = &policy.Resource{Type: policy.ResourceType(typ), Key: key}
		if typ == string(policy.ResourceTool) {
			tool, ok := tools[c.Resource]
			if !ok {
				t.Fatalf("%q: the seed has no registry.tool row for %s", c.Name, c.Resource)
			}
			r.Resource = &policy.Resource{Type: policy.ResourceTool, Tool: tool}
		}

		decided, derr := svc.Decide(t.Context(), r)
		previewed, perr := p.Preview(t.Context(), r)
		if derr != nil || perr != nil {
			t.Errorf("%q: Decide error %v, Preview error %v, want neither", c.Name, derr, perr)
			continue
		}
		dc := outcome{string(decided.Result), decided.ReasonCode, decided.Winning.Rule, decided.RoutedTo}
		pc := outcome{string(previewed.Result), previewed.ReasonCode, previewed.Winning.Rule, previewed.RoutedTo}
		if dc != pc {
			t.Errorf("%q: Decide = %+v, Preview = %+v, want the same", c.Name, dc, pc)
		}
		compared++
		if decided.Result == policy.ResultPending {
			pending++
		}
	}
	// 26 gateway cases, Model C's two (AURO-210) and AURO-44's Jordan on payroll
	// and Model E among them, and the approved ones are pending with no token.
	// A test that compared nothing, or no pending case, would pass for nothing.
	if compared != 26 || pending == 0 {
		t.Errorf("compared %d gateway cases, %d of them pending; want all 26, pending ones among them", compared, pending)
	}
}

// The binary serves ExtMcp on its one gRPC server (AURO-25's design). Without
// the registration the gateway's call fails as Unimplemented, which every
// other test here would miss.
func TestExtMcpIsServed(t *testing.T) {
	_, conn, _, _ := start(t)
	res, err := extmcppb.NewExtMcpClient(conn).CheckResponse(t.Context(), &extmcppb.McpResponse{Method: "resources/list"})
	if err != nil {
		t.Fatalf("CheckResponse: %v, want ExtMcp served", err)
	}
	if _, ok := res.GetResult().(*extmcppb.McpResponseResult_Error); !ok {
		t.Errorf("a method ExtMcp isn't configured for answered %T, want an error result", res.GetResult())
	}
}

// run gives ExtMcp a Previewer on the Holder its rules are built into
// (Piyal, #334). A Previewer on any other Holder answers unavailable, so
// toolaccess would hide every tool and every test above would still pass. So
// this starts run itself and lists the case system's tools as the intake agent,
// then as the Applicant helper for Maya, the demo's caller: each keeps all
// three, search allowed, update pending and send forbidden.
func TestRunListsToolsWithItsOwnRules(t *testing.T) {
	d := northwind(t)
	password := rand.Text()
	if _, err := d.Pool.Exec(t.Context(), "CREATE ROLE run_login LOGIN PASSWORD '"+password+"' IN ROLE auro_authorizer"); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(d.URL)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword("run_login", password)
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := lis.Addr().String()
	_ = lis.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx, addr, u.String(), slog.New(slog.NewJSONHandler(&output{}, nil))) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("run: %v", err)
		}
	})
	for deadline := time.Now().Add(30 * time.Second); healthcheck(addr, decideService) != nil; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no rules within 30 seconds")
		}
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	want := []string{"search_cases", "update_case", "send_case_file"}
	var listed []map[string]string
	for _, name := range want {
		listed = append(listed, map[string]string{"name": name})
	}
	body, _ := json.Marshal(map[string]any{"tools": listed})
	// ExtMcp claims every caller as an agent. The Applicant helper is registered
	// as a vendor_agent and acts for Maya, the demo's caller, so its list holds
	// only because Resolve takes the registered type on the gateway (#241).
	for _, caller := range []struct{ name, subject, oboIssuer, oboSubject string }{
		{"the intake agent", "agent-subject-0004", "", ""},
		{"the Applicant helper for Maya", "agent-subject-0005", people, "person-subject-0001"},
	} {
		md, _ := structpb.NewStruct(map[string]any{"auro_issuer": agents, "auro_subject": caller.subject, "auro_obo_issuer": caller.oboIssuer, "auro_obo_subject": caller.oboSubject})
		res, err := extmcppb.NewExtMcpClient(conn).CheckResponse(t.Context(), &extmcppb.McpResponse{
			ServiceNames: []string{"case-system"}, Method: "tools/list", MetadataContext: md, McpResponse: body,
		})
		if err != nil {
			t.Fatalf("%s: %v", caller.name, err)
		}
		var out struct{ Tools []struct{ Name string } }
		if err := json.Unmarshal(res.GetMutated(), &out); err != nil {
			t.Fatalf("%s: result %T isn't a mutated list: %v", caller.name, res.GetResult(), err)
		}
		var kept []string
		for _, tool := range out.Tools {
			kept = append(kept, tool.Name)
		}
		if !slices.Equal(kept, want) {
			t.Errorf("run's ExtMcp kept %q for %s, want %q", kept, caller.name, want)
		}
	}
}
