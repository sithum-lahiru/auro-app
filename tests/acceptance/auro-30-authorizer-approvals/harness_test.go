//go:build acceptance

// Package authorizerapprovals holds the locked acceptance tests of AURO-30,
// written from the plan before any code exists (ADR-007, ADR-008). They reach the
// system only as design.md's test strategy says:
//
//   - authorizer.Service, built by authorizer.New with decisionlog.Writer,
//     approvals.Retries and fake rules, on a dbtest database loaded with the
//     Northwind seed. Every pool the Service uses logs in as auro_authorizer,
//     through dbtest's PoolAs, so the grants of AURO-67 and AURO-28 apply.
//   - approvals.Retries.Open on its own, inside a transaction the test owns.
//   - For the two races, a log that wraps the real writer and holds each round's
//     first two before calls until both have arrived.
//   - One log capture per Service, as JSON lines.
//
// The fixtures are design.md's: scene 4's request, the case system's tools,
// which AURO-107's seed adds and a test inserts until develop has them, approved
// approvals and their tokens inserted as auro_registry would leave them, and T,
// the decision's clock reading, which a fixed clock gives every decision. The
// fake rules name AURO-107's gate, case-updates-need-approval. The writer records
// only rules the registry holds (AURO-18's first deviation), so the test inserts
// that rule too, in the pack that holds case-writes-need-approval, unless the
// registry already holds it. Tests arrange and read state with plain SQL through
// dbtest's Pool, the container's superuser.
//
// Each Test is one requirement of specs/authorizer-server/spec.md, and each
// subtest is one of its scenarios, by name. The scenarios marked "(unit test)"
// are the implementer's. The scenarios that run the binary, "the running
// Authorizer" ones and specs/gateway-decisions/spec.md's, are in ./binary.
//
// The names these tests use that aren't on develop yet are design.md's:
// approvals.NewRetries and Retries.Open, decisionlog.Resolved and Append's new
// before, and the new shapes of authorizer.Log and authorizer.Opening. So they
// can't compile until group 3.
package authorizerapprovals

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/authorizer"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
	"github.com/Type-B-Digital/auro/internal/policy"
)

// seedIssuer is the fictional issuer the seed puts its oidc identities under,
// through auro.seed_issuer, as AURO-28's locked tests set it.
const seedIssuer = "https://id.northwind.test/realms/auro"

// The registry keys the scenarios name: the seed's, and AURO-107's.
const (
	keyApplicantHelper = "applicant-helper"
	keyIntakeAgent     = "intake-agent"
	keyMaya            = "maya.chen"
	keyJordan          = "jordan.blake"
	keyCaseSystem      = "case-system"
	keyWritesGate      = "case-writes-need-approval"
	keyUpdatesGate     = "case-updates-need-approval"
	keyUpdateCase      = "case-system.update-case"
	keySearchCases     = "case-system.search-cases"
)

// The case system's tools as their connector names them, which is how scene 4's
// request names its resource.
const (
	toolConnector   = "case-system"
	toolUpdateCase  = "update_case"
	toolSearchCases = "search_cases"
)

// The gates' annotations, and how long an approved call has to retry.
const (
	gateApprovers = "finance-leads"
	gateExpires   = 24 * time.Hour
	retryWindow   = 15 * time.Minute
)

// The waits no scenario names: for one Decide, for a hook row to leave its
// queue, and for a held before call to meet the other one of its round.
const (
	callWait = 10 * time.Second
	rowWait  = 5 * time.Second
	holdWait = 5 * time.Second
)

// identity is an issuer and subject, as a way in names a principal.
type identity struct{ issuer, subject string }

func (i identity) as(typ policy.PrincipalType) policy.Principal {
	return policy.Principal{Type: typ, Issuer: i.issuer, Subject: i.subject}
}

// unseen is a person's identity that no registry.principal_identity holds: the
// seed's issuer, and a subject of its own each time.
func unseen() policy.Principal {
	return identity{issuer: seedIssuer, subject: "nw-unseen-" + randomHex(6)}.as(policy.PrincipalPerson)
}

// gate is one approval rule as the fake rules name it: its key, its pack's key,
// and its @approvers and @expires.
type gate struct {
	rule, policy string
	approvers    string
	expires      time.Duration
}

// seedIDs are the ids of the registry rows the scenarios name.
type seedIDs struct {
	helper, intake, maya, jordan uuid.UUID
	updateCase                   uuid.UUID
	updatesRule, updatesPolicy   uuid.UUID
	apply                        uuid.UUID
}

// env is one seeded database, and what a Service on it is built from.
type env struct {
	db   *dbtest.DB
	pool *pgxpool.Pool // PoolAs(t, "auro_authorizer"): the writer's and Retries'
	at   time.Time     // T, every decision's clock reading
	ids  seedIDs

	// The seeded identities, under seedIssuer.
	helper, intake, maya, jordan identity

	// The two gates, each with its pack.
	updates, writes gate

	log *lockedBuffer // what e.service's Services log
}

// newEnv is a migrated database with the Northwind seed, its identities under
// seedIssuer, and AURO-107's tools and gate added unless the seed has them.
func newEnv(t *testing.T) *env {
	t.Helper()
	d := dbtest.New(t)
	setSeedIssuer(t, d, seedIssuer)
	d.Seed(t)
	addCaseTools(t, d)
	addUpdatesGate(t, d)

	principal := func(key string) uuid.UUID {
		return queryID(t, d, `SELECT id::text FROM registry.principal WHERE key = $1::text`, key)
	}
	// Scene 4's resource is the one keyed case-system.update-case, and a request
	// names it as its connector does, so the two have to be one row.
	updateCase := queryID(t, d, `SELECT id::text FROM registry.resource WHERE type::text = 'tool' AND key = $1::text`, keyUpdateCase)
	if byName := queryID(t, d, `
		SELECT resource_id::text FROM registry.tool WHERE connector = $1::text AND tool_name = $2::text`,
		toolConnector, toolUpdateCase); byName != updateCase {
		t.Fatalf("setup: registry.tool names %s %s as resource %s, want the resource keyed %s, %s",
			toolConnector, toolUpdateCase, byName, keyUpdateCase, updateCase)
	}
	updatesPolicy, updatesPack := packOf(t, d, keyUpdatesGate)
	_, writesPack := packOf(t, d, keyWritesGate)

	return &env{
		db:   d,
		pool: d.PoolAs(t, roleAuthorizer),
		at:   time.Now().UTC().Truncate(time.Second),
		ids: seedIDs{
			helper:        principal(keyApplicantHelper),
			intake:        principal(keyIntakeAgent),
			maya:          principal(keyMaya),
			jordan:        principal(keyJordan),
			updateCase:    updateCase,
			updatesRule:   queryID(t, d, `SELECT id::text FROM registry.rule WHERE key = $1::text`, keyUpdatesGate),
			updatesPolicy: updatesPolicy,
			apply:         queryID(t, d, `SELECT id::text FROM registry.apply WHERE status = 'applied' ORDER BY started_at DESC LIMIT 1`),
		},
		helper:  identityOf(t, d, keyApplicantHelper),
		intake:  identityOf(t, d, keyIntakeAgent),
		maya:    identityOf(t, d, keyMaya),
		jordan:  identityOf(t, d, keyJordan),
		updates: gate{rule: keyUpdatesGate, policy: updatesPack, approvers: gateApprovers, expires: gateExpires},
		writes:  gate{rule: keyWritesGate, policy: writesPack, approvers: gateApprovers, expires: gateExpires},
		log:     &lockedBuffer{},
	}
}

// now is the Services' clock: always T.
func (e *env) now() time.Time { return e.at }

func newLogger(out *lockedBuffer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(out, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// build is a Service as design.md's test strategy builds it: approvals.Retries
// on e's pool, e's clock, and the rules, log, queue and log capture given.
func (e *env) build(rules authorizer.Rules, log authorizer.Log, deferred authorizer.Deferred, out *lockedBuffer) *authorizer.Service {
	return authorizer.New(authorizer.Config{
		Rules:     rules,
		Log:       log,
		Deferred:  deferred,
		Approvals: approvals.NewRetries(e.pool),
		Logger:    newLogger(out),
		Now:       e.now,
	})
}

// service is the Service most scenarios use: the real writer on e's pool, no
// queue, and e.log.
func (e *env) service(rules authorizer.Rules) *authorizer.Service {
	return e.build(rules, decisionlog.NewWriter(e.pool), nil, e.log)
}

// fakeRules is design.md's fake rules: one ruleset, under the seed's apply, that
// answers each request through answer.
type fakeRules struct {
	apply  uuid.UUID
	built  time.Time
	answer func(r policy.Request, approved bool) verdict
}

// verdict is what the fake rules answer: a result and its reason, and on pending
// the gate that holds it.
type verdict struct {
	result policy.Result
	code   string
	reason string
	gate   *gate
}

func (f fakeRules) Current(time.Time) (authorizer.Ruleset, bool) { return f, true }
func (f fakeRules) ApplyID() uuid.UUID                           { return f.apply }
func (f fakeRules) BuiltAt() time.Time                           { return f.built }

// Evaluate answers as a ruleset does (AURO-18's Evaluation): a decision whose id
// is minted as a UUIDv7 and whose apply is set, the request's data classes, and
// on pending the winning gate, named as the only match, with its annotations.
func (f fakeRules) Evaluate(r policy.Request, approved bool) authorizer.Evaluation {
	v := f.answer(r, approved)
	ev := authorizer.Evaluation{
		Decision: policy.Decision{
			ID:         newID(),
			Result:     v.result,
			Reason:     v.reason,
			ReasonCode: v.code,
			ApplyID:    f.apply,
		},
		DataClasses: append([]policy.DataClass{}, r.DataClasses...),
	}
	if v.gate != nil {
		ev.Decision.Winning = policy.Match{Rule: v.gate.rule, Policy: v.gate.policy, Effect: policy.EffectRequireApproval}
		ev.Decision.Matched = []policy.Match{ev.Decision.Winning}
		ev.Approvers = v.gate.approvers
		ev.Expires = v.gate.expires
	}
	return ev
}

// gated is the rules the scenarios give: g holds every request pending, and
// allows it when approved is true.
func (e *env) gated(g gate) fakeRules {
	return fakeRules{apply: e.ids.apply, built: e.at, answer: func(_ policy.Request, approved bool) verdict {
		if approved {
			return verdict{result: policy.ResultAllow, code: policy.ReasonAllowed, reason: "Allowed by the acceptance tests' rules."}
		}
		return verdict{
			result: policy.ResultPending,
			code:   policy.ReasonApprovalRequired,
			reason: "Waiting for approval under " + g.rule + ": a Finance lead approves this.",
			gate:   &g,
		}
	}}
}

// caseTool is the case system's tool name, as its connector names it.
func caseTool(name string) *policy.Resource {
	return &policy.Resource{Type: policy.ResourceTool, Tool: policy.Tool{Connector: toolConnector, Name: name}}
}

// scene4 is design.md's scene 4 request, what extmcp sends for the demo's
// update_case call: gateway, decision, signed; the Applicant helper's issuer and
// subject as an agent, which is how extmcp sends every actor, though its seeded
// principal is a vendor_agent; for Maya Chen; call on update_case; no token.
// Each call returns a new one, so a scenario can change a field of its own.
func (e *env) scene4() policy.Request {
	maya := e.maya.as(policy.PrincipalPerson)
	return policy.Request{
		EntryPoint:     policy.EntryPointGateway,
		Kind:           policy.KindDecision,
		Identification: policy.IdentificationSigned,
		Actor:          e.helper.as(policy.PrincipalAgent),
		OnBehalfOf:     &maya,
		Action:         policy.ActionCall,
		Resource:       caseTool(toolUpdateCase),
	}
}

// binding is who and what an approval is for: ADR-032's actor, person acted
// for, action and resource.
type binding struct {
	actor    uuid.UUID
	person   *uuid.UUID
	action   policy.Action
	resource uuid.UUID
}

// scene4Binding is what scene 4's request binds: the Applicant helper, for Maya
// Chen, calling case-system.update-case.
func (e *env) scene4Binding() binding {
	maya := e.ids.maya
	return binding{actor: e.ids.helper, person: &maya, action: policy.ActionCall, resource: e.ids.updateCase}
}

// forPerson is b, acting for person instead, or for nobody when person is nil.
func (b binding) forPerson(person *uuid.UUID) binding {
	b.person = person
	return b
}

// decide asks s once, under a deadline of its own.
func decide(t *testing.T, s *authorizer.Service, r policy.Request) (policy.Decision, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), callWait)
	defer cancel()
	return s.Decide(ctx, r)
}

// theRow is the log's one row whose id is id, read at once, because a gateway
// or Connect row is written before the answer. It reports an error and returns
// nil unless there is exactly one.
func (e *env) theRow(t *testing.T, what string, id uuid.UUID) map[string]any {
	t.Helper()
	rows := jsonRows(t, e.db, `SELECT to_jsonb(d)::text FROM decisions.decision d WHERE d.id = $1::uuid`, id.String())
	if len(rows) != 1 {
		t.Errorf("%s: the log holds %d rows with the answer's decision id %s, want 1", what, len(rows), id)
		return nil
	}
	return rows[0]
}

// waitForRow is theRow for a hook decision, whose row is written after the
// answer: it polls for up to rowWait.
func (e *env) waitForRow(t *testing.T, what string, id uuid.UUID) map[string]any {
	t.Helper()
	deadline := time.Now().Add(rowWait)
	for {
		rows := jsonRows(t, e.db, `SELECT to_jsonb(d)::text FROM decisions.decision d WHERE d.id = $1::uuid`, id.String())
		if len(rows) == 1 {
			return rows[0]
		}
		if len(rows) > 1 || time.Now().After(deadline) {
			t.Errorf("%s: %s after the answer the log holds %d rows with its decision id %s, want 1", what, rowWait, len(rows), id)
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// wantAllow wants an allow carrying approval, whose row says so. It reports
// whether the answer was an allow at all, so a caller knows a token check
// means something.
func (e *env) wantAllow(t *testing.T, what string, d policy.Decision, err error, approval uuid.UUID) bool {
	t.Helper()
	if err != nil {
		t.Errorf("%s: Decide returned an error, want an allow: %v", what, err)
		return false
	}
	if d.Result != policy.ResultAllow {
		t.Errorf("%s: the answer is %q with reason code %q, want an allow", what, d.Result, d.ReasonCode)
		return false
	}
	if d.ApprovalID != approval {
		t.Errorf("%s: the allow carries approval id %s, want %s", what, d.ApprovalID, approval)
	}
	if row := e.theRow(t, what, d.ID); row != nil {
		if row["result"] != "allow" {
			t.Errorf("%s: the row's result is %v, want allow", what, row["result"])
		}
		if !sameID(row["approval_id"], approval) {
			t.Errorf("%s: the allow row's approval_id is %v, want %s", what, row["approval_id"], approval)
		}
	}
	return true
}

// wantPending wants a pending answer with an approval id, whose row is pending
// and carries that id. It returns the id, or uuid.Nil when there's none to
// follow.
func (e *env) wantPending(t *testing.T, what string, d policy.Decision, err error) uuid.UUID {
	t.Helper()
	if err != nil {
		t.Errorf("%s: Decide returned an error, want a pending answer: %v", what, err)
		return uuid.Nil
	}
	if d.Result != policy.ResultPending {
		t.Errorf("%s: the answer is %q with reason code %q, want pending", what, d.Result, d.ReasonCode)
		return uuid.Nil
	}
	if d.ApprovalID == uuid.Nil {
		t.Errorf("%s: the pending answer carries no approval id", what)
		return uuid.Nil
	}
	if row := e.theRow(t, what, d.ID); row != nil {
		if row["result"] != "pending" {
			t.Errorf("%s: the row's result is %v, want pending", what, row["result"])
		}
		if !sameID(row["approval_id"], d.ApprovalID) {
			t.Errorf("%s: the pending row's approval_id is %v, want the answer's, %s", what, row["approval_id"], d.ApprovalID)
		}
	}
	return d.ApprovalID
}

// wantInvalid wants a recorded deny with approval_invalid.
func (e *env) wantInvalid(t *testing.T, what string, d policy.Decision, err error) {
	t.Helper()
	if err != nil {
		t.Errorf("%s: Decide returned an error, want a recorded deny with %s: %v", what, policy.ReasonApprovalInvalid, err)
		return
	}
	if d.Result != policy.ResultDeny || d.ReasonCode != policy.ReasonApprovalInvalid {
		t.Errorf("%s: the answer is %q with reason code %q, want a deny with %s", what, d.Result, d.ReasonCode, policy.ReasonApprovalInvalid)
		return
	}
	if row := e.theRow(t, what, d.ID); row != nil {
		if row["result"] != "deny" || row["reason_code"] != policy.ReasonApprovalInvalid {
			t.Errorf("%s: the row's result is %v with reason_code %v, want deny with %s",
				what, row["result"], row["reason_code"], policy.ReasonApprovalInvalid)
		}
	}
}

// wantNewApproval wants approval to be an approval that wasn't among before, the
// ids approvals.approval held, and is there now.
func (e *env) wantNewApproval(t *testing.T, what string, approval uuid.UUID, before []string) {
	t.Helper()
	if slices.ContainsFunc(before, func(id string) bool { return strings.EqualFold(id, approval.String()) }) {
		t.Errorf("%s: the answer carries approval %s, which was there before it, want a new approval", what, approval)
		return
	}
	if _, ok := e.approvalRow(t, approval); !ok {
		t.Errorf("%s: approvals.approval holds no row with the answer's approval id %s", what, approval)
	}
}

// wantOpenedUnderGate wants approval to be pending, to expire 24 hours after T,
// and to have exactly Jordan Blake, the one Finance lead, in its pool: what Open
// writes for finance-leads and 24 hours.
func (e *env) wantOpenedUnderGate(t *testing.T, what string, approval uuid.UUID) {
	t.Helper()
	a, ok := e.approvalRow(t, approval)
	if !ok {
		t.Errorf("%s: approvals.approval holds no row with id %s", what, approval)
		return
	}
	if a.status != "pending" {
		t.Errorf("%s: approval %s is %s, want pending", what, approval, a.status)
	}
	if want := e.at.Add(gateExpires); !a.expiresAt.Equal(want) {
		t.Errorf("%s: approval %s expires at %s, want T plus 24 hours, %s", what, approval, a.expiresAt, want)
	}
	if got, want := e.approversOf(t, approval), []string{e.ids.jordan.String()}; !slices.Equal(got, want) {
		t.Errorf("%s: approval %s's pool is %q, want exactly Jordan Blake, %q", what, approval, got, want)
	}
}

// sameID reports whether v, a column read through to_jsonb, is id.
func sameID(v any, id uuid.UUID) bool {
	s, ok := v.(string)
	return ok && strings.EqualFold(s, id.String())
}

// lockedBuffer is a log capture: a Service logs to it as JSON lines.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// events are the JSON lines whose msg is msg, in order.
func (l *lockedBuffer) events(msg string) []map[string]any {
	var found []map[string]any
	for line := range strings.Lines(l.String()) {
		var entry map[string]any
		if json.Unmarshal([]byte(line), &entry) != nil {
			continue
		}
		if entry["msg"] == msg {
			found = append(found, entry)
		}
	}
	return found
}

// wantNotLogged wants no line whose msg is msg.
func wantNotLogged(t *testing.T, out *lockedBuffer, msg string) {
	t.Helper()
	if lines := out.events(msg); len(lines) != 0 {
		t.Errorf("%s was logged %d times, want never: %v", msg, len(lines), lines)
	}
}

// newID is a new UUIDv7, as Auro's ids are.
func newID() uuid.UUID {
	return uuid.Must(uuid.NewV7())
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand never returns an error
	return hex.EncodeToString(b)
}
