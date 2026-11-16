//go:build acceptance

package copilotactivity

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/generated/authorizerpb"
)

// decideCall is one request the fake Authorizer received, and what it did.
//
// proto/CLAUDE.md: never print or log a DecideRequest. Failure messages here
// name single fields, and requestText is only ever searched.
type decideCall struct {
	req        *authorizerpb.DecideRequest
	unseen     error      // what the fake's own connection couldn't find, or nil
	code       codes.Code // what it answered
	decisionID string     // the decision it minted, when it answered OK
}

// fakeAuthorizer serves auro.authorizer.v1.AuthorizerService/Decide on a port
// of this machine, over plain gRPC, as the registry dials it. It answers OK with
// an allow and a new decision id, unless the request's refs.message is scripted
// to fail, or what the request names isn't in the database (see lookUp).
type fakeAuthorizer struct {
	authorizerpb.UnimplementedAuthorizerServiceServer

	addr string
	db   *dbtest.DB

	mu    sync.Mutex
	calls []decideCall
	fail  map[string]codes.Code // by refs["message"]
}

func newFakeAuthorizer(t *testing.T, d *dbtest.DB) *fakeAuthorizer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for the fake Authorizer: %v", err)
	}
	f := &fakeAuthorizer{addr: ln.Addr().String(), db: d, fail: map[string]codes.Code{}}
	srv := grpc.NewServer()
	authorizerpb.RegisterAuthorizerServiceServer(srv, f)
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(srv.Stop)
	return f
}

func (f *fakeAuthorizer) Decide(ctx context.Context, req *authorizerpb.DecideRequest) (*authorizerpb.DecideResponse, error) {
	call := decideCall{req: proto.Clone(req).(*authorizerpb.DecideRequest), code: codes.OK}
	call.unseen = f.lookUp(ctx, req)

	f.mu.Lock()
	scripted, failing := f.fail[req.GetRefs()["message"]]
	f.mu.Unlock()
	switch {
	case call.unseen != nil:
		call.code = codes.FailedPrecondition
	case failing:
		call.code = scripted
	default:
		call.decisionID = newUUID()
	}

	f.mu.Lock()
	f.calls = append(f.calls, call)
	f.mu.Unlock()

	if call.code != codes.OK {
		return nil, status.Error(call.code, "northwind fake authorizer")
	}
	return &authorizerpb.DecideResponse{
		DecisionId: call.decisionID,
		Result:     authorizerpb.Result_RESULT_ALLOW,
		Reason:     "Allowed by the Northwind fake Authorizer.",
		ReasonCode: "allowed",
	}, nil
}

// lookUp is what the real Authorizer's database needs before it can record the
// decision (design.md, "Interactions"): the interaction the request reads, under
// the key-share lock that decisions.decision's foreign key takes, and the
// identity of the person the actor acted for. It runs on the fake's own
// connection with a 1-second statement timeout, so it sees only what the
// registry has committed, and a row lock the foreign key would wait on, such as
// FOR UPDATE, times out.
func (f *fakeAuthorizer) lookUp(ctx context.Context, req *authorizerpb.DecideRequest) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return pgx.BeginFunc(ctx, f.db.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL statement_timeout = '1s'`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT id::text FROM connect.interaction WHERE id = $1::uuid FOR KEY SHARE`,
			req.GetInteractionId())
		if err != nil {
			return fmt.Errorf("look up the interaction: %w", err)
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return fmt.Errorf("look up the interaction: %w", err)
		}
		if len(ids) != 1 {
			return errors.New("no committed connect.interaction has the request's interaction_id")
		}
		if p := req.GetOnBehalfOf(); p != nil {
			var n int
			err := tx.QueryRow(ctx, `
				SELECT count(*) FROM registry.principal_identity WHERE issuer = $1 AND subject = $2`,
				p.GetIssuer(), p.GetSubject()).Scan(&n)
			if err != nil {
				return fmt.Errorf("look up on_behalf_of's identity: %w", err)
			}
			if n != 1 {
				return errors.New("no committed registry.principal_identity has on_behalf_of's issuer and subject")
			}
		}
		return nil
	})
}

// failWith makes every request whose refs.message is message fail with code,
// until answerOK.
func (f *fakeAuthorizer) failWith(message string, code codes.Code) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail[message] = code
}

func (f *fakeAuthorizer) answerOK(message string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.fail, message)
}

// mark is how many requests have arrived so far, for since.
func (f *fakeAuthorizer) mark() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

// since is every request that arrived after mark, in order.
func (f *fakeAuthorizer) since(mark int) []decideCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls[mark:])
}

// callsFor is every request whose refs.message is message, in order.
func (f *fakeAuthorizer) callsFor(message string) []decideCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var found []decideCall
	for _, call := range f.calls {
		if call.req.GetRefs()["message"] == message {
			found = append(found, call)
		}
	}
	return found
}

// unseenReport says which requests named something the fake couldn't see, for
// failure messages. It is empty when there were none.
func (f *fakeAuthorizer) unseenReport() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var lines []string
	for _, call := range f.calls {
		if call.unseen != nil {
			lines = append(lines, fmt.Sprintf("  refs.message %q: %v", call.req.GetRefs()["message"], call.unseen))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "the fake Authorizer answered FAILED_PRECONDITION, because its own connection couldn't see what these named:\n" +
		strings.Join(lines, "\n")
}

// wantPrincipal wants the request's principal what to be typ, issuer and subject.
func wantPrincipal(t *testing.T, what string, got *authorizerpb.Principal, typ authorizerpb.PrincipalType, issuer, subject string) {
	t.Helper()
	if got == nil {
		t.Errorf("the request has no %s, want %s %q %q", what, typ, issuer, subject)
		return
	}
	if got.GetType() != typ || got.GetIssuer() != issuer || got.GetSubject() != subject {
		t.Errorf("the request's %s is %s %q %q, want %s %q %q",
			what, got.GetType(), got.GetIssuer(), got.GetSubject(), typ, issuer, subject)
	}
}

// wantDataSource wants the request's resource to be the data source key.
func wantDataSource(t *testing.T, req *authorizerpb.DecideRequest, key string) {
	t.Helper()
	res := req.GetResource()
	if res.GetType() != authorizerpb.ResourceType_RESOURCE_TYPE_DATA_SOURCE || res.GetKey() != key {
		t.Errorf("the request's resource is %s %q, want %s %q",
			res.GetType(), res.GetKey(), authorizerpb.ResourceType_RESOURCE_TYPE_DATA_SOURCE, key)
	}
}

// labelsOf is the request's labels as vendor/account/id, sorted.
func labelsOf(req *authorizerpb.DecideRequest) []string {
	var out []string
	for _, l := range req.GetLabels() {
		out = append(out, l.GetVendor()+"/"+l.GetAccount()+"/"+l.GetId())
	}
	slices.Sort(out)
	return out
}

// labelOf is one label as labelsOf writes it.
func labelOf(account, id string) string {
	return vendor + "/" + account + "/" + id
}

// refKeys is the request's refs keys, sorted.
func refKeys(req *authorizerpb.DecideRequest) []string {
	return slices.Sorted(maps.Keys(req.GetRefs()))
}

// findingsText is the request's findings as JSON, for searching.
func findingsText(t *testing.T, req *authorizerpb.DecideRequest) string {
	t.Helper()
	findings := req.GetFindings()
	if findings == nil {
		return "{}"
	}
	data, err := protojson.Marshal(findings)
	if err != nil {
		t.Fatalf("encode the request's findings: %v", err)
	}
	return string(data)
}

// requestText is the whole request as JSON, for searching. Never print it.
func requestText(t *testing.T, req *authorizerpb.DecideRequest) string {
	t.Helper()
	data, err := protojson.Marshal(req)
	if err != nil {
		t.Fatalf("encode a request: %v", err)
	}
	return string(data)
}
