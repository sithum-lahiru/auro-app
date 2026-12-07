//go:build acceptance

// Package candecide holds the locked acceptance tests of AURO-238's console-api
// delta, written from the plan before any code exists (ADR-007, ADR-008).
// design.md's test strategy fixes what they cover: each pool a scenario adds is
// built by approvals.Open, as auro_authorizer, on a dbtest database loaded with
// the Northwind seed, where Jordan Blake is in finance-leads and Maya Chen, an
// admin, isn't. They reach the registry as AURO-28's and AURO-64's locked
// harnesses do:
//
//   - The console's operations through api.NewHandler, on an api.Server holding
//     decisionlog.NewReader, approvals.NewReader and approvals.NewService over
//     one pool on a login in role auro_registry, as the registry's binary uses.
//     The service reads the wall clock, as the list does outside unit tests
//     (design.md, "Go: internal/api": s.now is time.Now outside tests).
//   - Sessions from auth.New over auth.NewPostgres, with an authtest.Issuer that
//     signs the seed's people in under their seeded identities, so each session
//     is the seeded person's.
//   - Plain SQL through dbtest's Pool, the container's superuser, to arrange and
//     read state.
//
// They read only the JSON the API answers, and use only names already on
// develop, so they compile before the change. "in the contract" reads the
// committed api/jsonschema/ and passes from group 1; the rest pass from group 2.
//
// "Scene 4's approval" on the seeded database is the seed's one pending approval
// (specs/demo-environment, "one pending decision and one pack"), read before any
// test adds a row, and "scene 4's pending decision" is the seeded pending
// decision that links to it.
//
// Each Test is one requirement of specs/console-api/spec.md's delta, and each
// subtest one of its scenarios, by name. Scenarios marked "(unit test)" are the
// implementer's, and aren't here. The data-model delta's are in ./datamodel.
package candecide

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/api"
	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/auth"
	"github.com/Type-B-Digital/auro/internal/auth/authtest"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
	"github.com/Type-B-Digital/auro/internal/identity"
)

// publicURL is the console's origin, as AURO-85's tests have it, so the session
// cookie is auro_session.
const (
	publicURL     = "http://127.0.0.1:8080"
	sessionCookie = "auro_session"
)

// issuerURL is the fictional issuer the seed puts its people under, through
// auro.seed_issuer, and the one the fake issuer signs them in with.
const issuerURL = "https://id.northwind.test/realms/auro"

// The registry keys the scenarios name, all the seed's.
const (
	keyIntakeAgent  = "intake-agent"
	keyMaya         = "maya.chen"
	keyJordan       = "jordan.blake"
	keyCaseSystem   = "case-system"
	keyWritesGate   = "case-writes-need-approval"
	keyFinanceLeads = "finance-leads"
)

// financeLeadsName is finance-leads' display name in the seed, as the delta's
// "the seeded approval" names it.
const financeLeadsName = "Finance leads"

// Scene 4's opening, as AURO-28's locked harness defines it.
const (
	gateExpires = 24 * time.Hour
	sceneAction = "write"
	sceneReason = "Writes to the case system need a Finance lead's approval."
)

const (
	approvalsPath = "/api/v1/approvals"
	decisionsPath = "/api/v1/decisions"
)

// env is one migrated database with the Northwind seed, and the registry's
// public API over it.
type env struct {
	db       *dbtest.DB
	pool     *pgxpool.Pool // on a login in role auro_registry
	ids      seedIDs
	scene4   uuid.UUID // the seed's one pending approval
	issuer   *authtest.Issuer
	sessions *auth.Service
	handler  http.Handler // api.NewHandler: the public listener
	log      *lockedBuffer
}

func newEnv(t *testing.T) *env {
	t.Helper()
	d := dbtest.New(t)
	setSeedIssuer(t, d, issuerURL)
	d.Seed(t)
	e := &env{
		db:     d,
		ids:    readSeedIDs(t, d),
		scene4: seededPending(t, d),
		issuer: &authtest.Issuer{},
		log:    &lockedBuffer{},
	}
	e.pool = newPool(t, registryLogin(t, d))
	e.sessions = auth.New(auth.NewPostgres(e.pool), e.issuer, publicURL)
	e.handler = api.NewHandler(api.Config{
		PublicURL: publicURL,
		IssuerURL: issuerURL,
		Logger:    slog.New(slog.NewJSONHandler(e.log, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}, e.sessions, &api.Server{
		Decisions:       decisionlog.NewReader(e.pool),
		Approvals:       approvals.NewReader(e.pool),
		ApprovalService: approvals.NewService(e.pool, time.Now),
	})
	return e
}

// registryLogin creates a login in role auro_registry, as the registry's binary
// uses, and returns its DATABASE_URL. The name is its own, so it can't meet
// another database's login on the same server.
func registryLogin(t *testing.T, d *dbtest.DB) string {
	t.Helper()
	role := "auro_registry_login_" + randomHex(6)
	password := randomHex(16)
	mustExec(t, d, "CREATE ROLE "+role+" LOGIN PASSWORD '"+password+"' IN ROLE auro_registry")
	u, err := url.Parse(d.URL)
	if err != nil || u.Host == "" {
		t.Fatalf("dbtest's URL is not a URL with a host: %v", err)
	}
	u.User = url.UserPassword(role, password)
	return u.String()
}

// newPool is a pool of its own on loginURL.
func newPool(t *testing.T, loginURL string) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(loginURL)
	if err != nil {
		t.Fatalf("parse the registry login's URL: %v", err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("connect as the registry's login: %v", err)
	}
	t.Cleanup(func() { closeWithin(pool, 2*time.Second) })
	return pool
}

// closeWithin closes pool, and stops waiting after d.
func closeWithin(pool *pgxpool.Pool, d time.Duration) {
	done := make(chan struct{})
	go func() {
		pool.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(d):
	}
}

// seedIDs are the ids of the seed's rows the scenarios name.
type seedIDs struct {
	intakeAgent, maya, jordan uuid.UUID
	caseSystem                uuid.UUID
	writesRule, writesPolicy  uuid.UUID
	apply                     uuid.UUID
	financeLeads              uuid.UUID
}

func readSeedIDs(t *testing.T, d *dbtest.DB) seedIDs {
	t.Helper()
	principal := func(key string) uuid.UUID {
		return queryID(t, d, `SELECT id::text FROM registry.principal WHERE key = $1::text`, key)
	}
	return seedIDs{
		intakeAgent: principal(keyIntakeAgent),
		maya:        principal(keyMaya),
		jordan:      principal(keyJordan),
		caseSystem: queryID(t, d, `
			SELECT id::text FROM registry.resource WHERE type::text = 'system' AND key = $1::text`, keyCaseSystem),
		writesRule:   queryID(t, d, `SELECT id::text FROM registry.rule WHERE key = $1::text`, keyWritesGate),
		writesPolicy: packOf(t, d, keyWritesGate),
		apply: queryID(t, d, `
			SELECT id::text FROM registry.apply WHERE status = 'applied' ORDER BY started_at DESC LIMIT 1`),
		financeLeads: queryID(t, d, `SELECT id::text FROM registry."group" WHERE key = $1::text`, keyFinanceLeads),
	}
}

// seededPending is scene 4's approval on the seeded database: the seed's one
// pending approval.
func seededPending(t *testing.T, d *dbtest.DB) uuid.UUID {
	t.Helper()
	ids := allStrings(t, d, `SELECT id::text FROM approvals.approval WHERE status = 'pending'`)
	if len(ids) != 1 {
		t.Fatalf("setup: the seed holds %d pending approvals, want scene 4's alone: %q", len(ids), ids)
	}
	id, err := uuid.Parse(ids[0])
	if err != nil {
		t.Fatalf("setup: scene 4's approval id %q isn't a UUID: %v", ids[0], err)
	}
	return id
}

// session is one completed sign-in.
type session struct {
	cookie      string
	principalID uuid.UUID
}

// signIn signs a seeded person in under their seeded identity, with roles, and
// wants the session to be the seeded person's.
func (e *env) signIn(t *testing.T, key string, roles ...string) session {
	t.Helper()
	ctx := t.Context()
	e.issuer.Claims = identity.Claims{Issuer: issuerURL, Subject: e.subjectOf(t, key), Roles: roles}
	l, _, err := e.sessions.Begin(ctx, "/")
	if err != nil {
		t.Fatalf("start a sign-in: %v", err)
	}
	in, err := e.sessions.Complete(ctx, l.Value(), l.State, e.issuer.Approve(l.State))
	if err != nil {
		t.Fatalf("sign %s in: %v", key, err)
	}
	want := queryID(t, e.db, `SELECT id::text FROM registry.principal WHERE key = $1::text`, key)
	if in.PrincipalID != want {
		t.Fatalf("%s signed in as principal %s, want their seeded principal %s", key, in.PrincipalID, want)
	}
	return session{cookie: in.Cookie, principalID: in.PrincipalID}
}

// subjectOf is a seeded person's subject under issuerURL.
func (e *env) subjectOf(t *testing.T, key string) string {
	t.Helper()
	return queryString(t, e.db, `
		SELECT i.subject FROM registry.principal p
		JOIN registry.principal_identity i ON i.principal_id = p.id
		WHERE p.key = $1::text AND i.issuer = $2::text AND i.kind = 'oidc'`, key, issuerURL)
}

// opening is scene 4's opening, requested now, with new ids: the intake agent
// writes to the case system under case-writes-need-approval, acting for nobody,
// with finance-leads as its approvers. A scenario changes the actor or the
// person acted for.
func (e *env) opening() approvals.Opening {
	resource := e.ids.caseSystem
	return approvals.Opening{
		ID:                newID(),
		PendingDecisionID: newID(),
		RequestedAt:       time.Now().UTC().Truncate(time.Second),
		Approvers:         keyFinanceLeads,
		Expires:           gateExpires,
		ActorID:           e.ids.intakeAgent,
		Action:            sceneAction,
		ResourceID:        &resource,
		RuleID:            e.ids.writesRule,
		PolicyID:          e.ids.writesPolicy,
		ApplyID:           e.ids.apply,
		Reason:            sceneReason,
	}
}

// open runs approvals.Open with o as auro_authorizer, in a transaction the test
// owns, and commits it, as the Authorizer's pending-decision transaction does.
func (e *env) open(t *testing.T, o approvals.Opening) uuid.UUID {
	t.Helper()
	ctx := t.Context()
	tx, err := e.db.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("setup: begin Open's transaction: %v", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+roleAuthorizer); err != nil {
		t.Fatalf("setup: set the role to %s: %v", roleAuthorizer, err)
	}
	if err := approvals.Open(ctx, tx, o); err != nil {
		t.Fatalf("setup: Open: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("setup: commit Open's transaction: %v", err)
	}
	return o.ID
}

// response is what the handler answered.
type response struct {
	status int
	header http.Header
	body   []byte
}

// send sends one request through the handler.
func (e *env) send(t *testing.T, method, path string, header http.Header, body []byte) response {
	t.Helper()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req := httptest.NewRequestWithContext(t.Context(), method, publicURL+path, reader)
	for name, values := range header {
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	res := rec.Result()
	data, _ := io.ReadAll(res.Body) // a recorder's body never fails to read
	return response{status: res.StatusCode, header: res.Header, body: data}
}

// get sends a GET with s's session. path may carry a query.
func (e *env) get(t *testing.T, path string, s session) response {
	t.Helper()
	return e.send(t, http.MethodGet, path, http.Header{"Cookie": {sessionCookie + "=" + s.cookie}}, nil)
}

// post sends body as the console's own page sends a write, with s's session.
func (e *env) post(t *testing.T, path string, s session, body []byte) response {
	t.Helper()
	return e.send(t, http.MethodPost, path, http.Header{
		"Content-Type":   {"application/json"},
		"Sec-Fetch-Site": {"same-origin"},
		"Origin":         {publicURL},
		"Cookie":         {sessionCookie + "=" + s.cookie},
	}, body)
}

func approvalPath(approval uuid.UUID, verb string) string {
	return approvalsPath + "/" + approval.String() + "/" + verb
}

// wantOK fails the test unless resp is a 200.
func (e *env) wantOK(t *testing.T, what string, resp response) {
	t.Helper()
	if resp.status != http.StatusOK {
		t.Fatalf("%s answered %d, want 200:\n%s\nlog:\n%s", what, resp.status, resp.body, e.log.tail())
	}
}

// object is a JSON object as it was answered, so a test can tell an absent
// property from a null or a false one.
func object(t *testing.T, what string, body []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("%s isn't a JSON object: %v\n%s", what, err, body)
	}
	return out
}

const maxPages = 100

// listAll is every ApprovalSummary s's session lists with query, as JSON
// objects, following nextCursor until a page has none. A nil query lists
// pending approvals, as the inbox does.
func (e *env) listAll(t *testing.T, s session, query url.Values) []map[string]any {
	t.Helper()
	q := url.Values{}
	for name, values := range query {
		q[name] = slices.Clone(values)
	}
	var items []map[string]any
	for range maxPages {
		target := approvalsPath
		if len(q) > 0 {
			target += "?" + q.Encode()
		}
		resp := e.get(t, target, s)
		e.wantOK(t, "GET "+target, resp)
		var page struct {
			Items      []map[string]any `json:"items"`
			NextCursor *string          `json:"nextCursor"`
		}
		if err := json.Unmarshal(resp.body, &page); err != nil {
			t.Fatalf("GET %s answered a body that isn't an ApprovalSummaryPage: %v\n%s", target, err, resp.body)
		}
		items = append(items, page.Items...)
		if page.NextCursor == nil || *page.NextCursor == "" {
			return items
		}
		q.Set("cursor", *page.NextCursor)
	}
	t.Fatalf("GET %s gave more than %d pages", approvalsPath, maxPages)
	return nil
}

// listed is the ApprovalSummary of approval among those s's session lists with
// query, failing the test when it isn't listed.
func (e *env) listed(t *testing.T, s session, query url.Values, approval uuid.UUID) map[string]any {
	t.Helper()
	items := e.listAll(t, s, query)
	for _, item := range items {
		if sameID(item["id"], approval) {
			return item
		}
	}
	t.Fatalf("approval %s isn't among the %d approvals listed with %q (%s)",
		approval, len(items), query.Encode(), e.state(t, approval))
	return nil
}

// wantCanDecide wants summary, an ApprovalSummary of approval, to carry
// canDecide as the boolean want.
func (e *env) wantCanDecide(t *testing.T, what string, summary map[string]any, approval uuid.UUID, want bool) {
	t.Helper()
	v, present := summary["canDecide"]
	got, isBool := v.(bool)
	switch {
	case !present:
		t.Errorf("%s has no canDecide, want %t:\n%s", what, want, describe(summary))
	case !isBool:
		t.Errorf("%s's canDecide is %s, want the boolean %t", what, describe(v), want)
	case got != want:
		t.Errorf("%s's canDecide is %t, want %t (%s)", what, got, want, e.state(t, approval))
	}
}

// wantFinanceLeads wants summary's approverGroup to be a GroupRef of
// finance-leads, with its id and key, and with displayName when it isn't empty.
func (e *env) wantFinanceLeads(t *testing.T, what string, summary map[string]any, displayName string) {
	t.Helper()
	v, present := summary["approverGroup"]
	if !present {
		t.Errorf("%s has no approverGroup, want %s:\n%s", what, keyFinanceLeads, describe(summary))
		return
	}
	group, ok := v.(map[string]any)
	if !ok {
		t.Errorf("%s's approverGroup is %s, want a GroupRef of %s", what, describe(v), keyFinanceLeads)
		return
	}
	if got := group["key"]; got != keyFinanceLeads {
		t.Errorf("%s's approverGroup.key is %s, want %q", what, describe(got), keyFinanceLeads)
	}
	if !sameID(group["id"], e.ids.financeLeads) {
		t.Errorf("%s's approverGroup.id is %s, want %s's id, %s", what, describe(group["id"]), keyFinanceLeads, e.ids.financeLeads)
	}
	if displayName != "" && group["displayName"] != displayName {
		t.Errorf("%s's approverGroup.displayName is %s, want %q", what, describe(group["displayName"]), displayName)
	}
}

// wantProblem wants status and a Problem of type typ, as application/problem+json.
func wantProblem(t *testing.T, what string, resp response, status int, typ string) {
	t.Helper()
	if resp.status != status {
		t.Errorf("%s answered %d, want %d %s:\n%s", what, resp.status, status, typ, resp.body)
		return
	}
	contentType := resp.header.Get("Content-Type")
	if mediaType, _, err := mime.ParseMediaType(contentType); err != nil || mediaType != "application/problem+json" {
		t.Errorf("%s: the %d's Content-Type is %q, want application/problem+json", what, status, contentType)
	}
	var body map[string]any
	_ = json.Unmarshal(resp.body, &body)
	if got := str(body["type"]); got != typ {
		t.Errorf("%s: the %d's type is %q, want %q:\n%s", what, status, got, typ, resp.body)
	}
}

// sameID reports whether v is the text of id, in any case.
func sameID(v any, id uuid.UUID) bool {
	s, ok := v.(string)
	return ok && strings.EqualFold(s, id.String())
}

// describe is v as compact JSON, for failure messages.
func describe(v any) string {
	if v == nil {
		return "null"
	}
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(data)
}

// str is v when it's a string, and "" otherwise.
func str(v any) string {
	s, _ := v.(string)
	return s
}

// lockedBuffer is where the handler logs, as JSON lines.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

// tail is the end of the log, for failure messages.
func (l *lockedBuffer) tail() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := l.buf.String()
	if len(out) > 4000 {
		out = "..." + out[len(out)-4000:]
	}
	return out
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
