//go:build acceptance

// Package approvalsservice holds the locked acceptance tests of AURO-28, written
// from the plan before any code exists (ADR-007, ADR-008). They reach the system
// only as design.md's test strategy fixes:
//
//   - The data-model delta as SQL under each role, on a dbtest database loaded
//     with the Northwind seed.
//   - approvals.Open as auro_authorizer, inside a transaction the test owns.
//   - The console's two operations through api.NewHandler, and the bot's two
//     through api.NewInternalHandler with Config.TeamsBot set, both on
//     &api.Server{ApprovalService: approvals.NewService(pool, clock)} with a fake
//     clock. Sessions come from auth.New over auth.NewPostgres, as AURO-119's
//     locked harness builds it, with an authtest.Issuer that signs the seed's
//     people in under their seeded identities, so each session is the seeded
//     person's.
//   - The notifier through approvals.Notifier.Once, with a teamsbot.Client
//     pointed at an httptest stub of the bot. Scenarios count ticks, never wall
//     time, and two Notifiers on one database stand for two replicas. Each
//     counts only the stub's requests that name the approval it opened, because
//     the seed's own pending approval already has a sent teams notification.
//   - One log capture, as JSON lines, given to both handlers and the notifier.
//
// The service pools log in as a member of auro_registry, as the registry binary
// does. Tests arrange and read state with plain SQL through dbtest's Pool, the
// container's superuser. Nothing here imports cmd/registry.
//
// ApprovalSummary, PrincipalRef, ResourceRef and RuleRef are AURO-64's, and this
// plan doesn't spell out their fields. So a test reads the fields the spec names
// (status, decidedBy, decidedAt), takes a reference to name a registry object
// when it carries that object's id or key (refersTo), and reads the committed
// OpenAPI document for every field list it needs.
//
// Each Test is one requirement of specs/approvals/spec.md or of the
// specs/data-model/spec.md delta, and each subtest is one of its scenarios, by
// name. The scenarios marked "(unit test)" are the implementer's.
package approvalsservice

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/api"
	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/auth"
	"github.com/Type-B-Digital/auro/internal/auth/authtest"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/identity"
)

// publicURL is the console's origin, as AURO-85's tests have it, so the session
// cookie is auro_session. internalURL is only where requests to the internal
// listener say they are going; the handler is called directly.
const (
	publicURL     = "http://127.0.0.1:8080"
	internalURL   = "http://127.0.0.1:8081"
	sessionCookie = "auro_session"
)

// issuerURL is the fictional issuer the seed puts its people under, through
// auro.seed_issuer, and the one the fake issuer signs them in with.
const issuerURL = "https://id.northwind.test/realms/auro"

// The seed's rows the scenarios name, by registry key. Keys are bare, as the
// seed's are.
const (
	keyIntakeAgent     = "intake-agent"
	keyApplicantHelper = "applicant-helper"
	keyMaya            = "maya.chen"
	keyJordan          = "jordan.blake"
	keyPriya           = "priya.nair"
	keyCaseSystem      = "case-system"
	keyRule            = "case-writes-need-approval"
	keyPolicy          = "privacy-act-starter"
)

// Scene 4's opening, as design.md's test strategy defines it.
const (
	sceneApprovers = "finance-leads"
	sceneExpires   = 24 * time.Hour
	sceneAction    = "write"
	sceneReason    = "Writes to the case system need a Finance lead's approval."
)

// fakeClock is the clock every Service here reads, so every recorded time, every
// expiry check and the notifier's backoff move only when a test moves it.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = at
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// env is one migrated database with the Northwind seed, and the registry's side
// of approvals built on it as design.md's test strategy says.
type env struct {
	db       *dbtest.DB
	loginURL string        // a DATABASE_URL for a login in role auro_registry
	pool     *pgxpool.Pool // the service's pool, on that login
	ids      seedIDs
	clock    *fakeClock
	log      *lockedBuffer
	logger   *slog.Logger
	issuer   *authtest.Issuer
	sessions *auth.Service
	service  *approvals.Service
	public   http.Handler // api.NewHandler: the public listener
	internal http.Handler // api.NewInternalHandler: the listener that isn't published
	botToken string       // the token the bot sends; the handlers hold its SHA-256
	botID    uuid.UUID    // the teams-bot principal
}

func newEnv(t *testing.T) *env {
	t.Helper()
	d := newSeededDB(t)
	e := &env{
		db:       d,
		loginURL: registryLogin(t, d),
		ids:      readSeedIDs(t, d),
		clock:    &fakeClock{now: time.Now().UTC().Truncate(time.Second)},
		log:      &lockedBuffer{},
		issuer:   &authtest.Issuer{},
		botToken: "northwind-bot-" + randomHex(24),
	}
	e.pool = e.newPool(t)
	e.logger = slog.New(slog.NewJSONHandler(e.log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	e.botID = addBotPrincipal(t, d)
	e.sessions = auth.New(auth.NewPostgres(e.pool), e.issuer, publicURL)
	e.service = approvals.NewService(e.pool, e.clock.Now)

	cfg := api.Config{
		PublicURL: publicURL,
		IssuerURL: issuerURL,
		Logger:    e.logger,
		TeamsBot:  &api.BotToken{SHA256: sha256.Sum256([]byte(e.botToken)), PrincipalID: e.botID},
	}
	srv := &api.Server{ApprovalService: e.service}
	e.public = api.NewHandler(cfg, e.sessions, srv)
	e.internal = api.NewInternalHandler(cfg, srv)
	return e
}

// newSeededDB is a migrated database with the Northwind seed, its people under
// issuerURL.
func newSeededDB(t *testing.T) *dbtest.DB {
	t.Helper()
	d := dbtest.New(t)
	setSeedIssuer(t, d, issuerURL)
	d.Seed(t)
	return d
}

// registryLogin creates a login in role auro_registry, as the registry's
// binary uses, and returns its DATABASE_URL. The name is its own, so it can't
// meet another database's login on the same server.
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

// newPool is a pool of its own on the registry's login. Ten requests at once
// each want a connection, so it holds more than pgxpool's default.
func (e *env) newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(e.loginURL)
	if err != nil {
		t.Fatalf("parse the registry login's URL: %v", err)
	}
	cfg.MaxConns = 16
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("connect as the registry's login: %v", err)
	}
	t.Cleanup(func() { closeWithin(pool, 2*time.Second) })
	return pool
}

// closeWithin closes pool, and stops waiting after d. A notifier keeps its
// lock's connection for as long as it runs, and pgxpool's Close waits for every
// connection it lent.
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

// addBotPrincipal is the active app principal teams-bot, which cmd/registry
// creates at start-up when AURO_TEAMS_BOT_TOKEN_SHA256 is set (design.md,
// Configuration). It returns its id.
func addBotPrincipal(t *testing.T, d *dbtest.DB) uuid.UUID {
	t.Helper()
	mustExec(t, d, `
		INSERT INTO registry.principal (id, type, key, display_name, source, status, created_at, updated_at)
		VALUES ($1, 'app', 'teams-bot', 'Northwind Teams bot', 'declared', 'active', now(), now())
		ON CONFLICT (key) DO NOTHING`, newID().String())
	return queryID(t, d, `SELECT id::text FROM registry.principal WHERE key = 'teams-bot'`)
}

// seedIDs are the ids of the seed's rows that scene 4 names.
type seedIDs struct {
	intakeAgent, applicantHelper uuid.UUID
	maya, jordan, priya          uuid.UUID
	caseSystem                   uuid.UUID
	rule, policy, apply          uuid.UUID
}

func readSeedIDs(t *testing.T, d *dbtest.DB) seedIDs {
	t.Helper()
	principal := func(key string) uuid.UUID {
		return queryID(t, d, `SELECT id::text FROM registry.principal WHERE key = $1`, key)
	}
	return seedIDs{
		intakeAgent:     principal(keyIntakeAgent),
		applicantHelper: principal(keyApplicantHelper),
		maya:            principal(keyMaya),
		jordan:          principal(keyJordan),
		priya:           principal(keyPriya),
		caseSystem:      queryID(t, d, `SELECT id::text FROM registry.resource WHERE type::text = 'system' AND key = $1`, keyCaseSystem),
		rule:            queryID(t, d, `SELECT id::text FROM registry.rule WHERE key = $1`, keyRule),
		policy:          queryID(t, d, `SELECT id::text FROM registry.policy WHERE key = $1`, keyPolicy),
		apply:           queryID(t, d, `SELECT id::text FROM registry.apply WHERE status = 'applied' ORDER BY started_at DESC LIMIT 1`),
	}
}

// session is one completed sign-in.
type session struct {
	cookie      string
	principalID uuid.UUID
}

// signIn signs a seeded person in under their seeded identity, with roles, as
// AURO-85's harness signs people in, and wants the session to be the seeded
// person's.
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
	want := queryID(t, e.db, `SELECT id::text FROM registry.principal WHERE key = $1`, key)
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
		WHERE p.key = $1 AND i.issuer = $2 AND i.kind = 'oidc'`, key, issuerURL)
}

// identities are every identity a principal holds, as "issuer subject", sorted.
func (e *env) identities(t *testing.T, principal uuid.UUID) []string {
	t.Helper()
	return sorted(allStrings(t, e.db, `
		SELECT issuer || ' ' || subject FROM registry.principal_identity WHERE principal_id = $1`,
		principal.String()))
}

// sceneFour is scene 4's opening, requested at at, with new ids.
func (e *env) sceneFour(at time.Time) approvals.Opening {
	resource := e.ids.caseSystem
	return approvals.Opening{
		ID:                newID(),
		PendingDecisionID: newID(),
		RequestedAt:       at,
		Approvers:         sceneApprovers,
		Expires:           sceneExpires,
		ActorID:           e.ids.intakeAgent,
		Action:            sceneAction,
		ResourceID:        &resource,
		RuleID:            e.ids.rule,
		PolicyID:          e.ids.policy,
		ApplyID:           e.ids.apply,
		Reason:            sceneReason,
	}
}

// open runs approvals.Open as auro_authorizer in a transaction the test owns,
// then each step after it in the same transaction. It commits when commit is
// true and rolls back otherwise, and returns Open's error. After an error it
// still commits when asked, so a test can see that Open wrote nothing.
func (e *env) open(t *testing.T, o approvals.Opening, commit bool, after ...func(context.Context, pgx.Tx) error) error {
	t.Helper()
	ctx := t.Context()
	tx, err := e.db.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin Open's transaction: %v", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+roleAuthorizer); err != nil {
		t.Fatalf("set the role to %s: %v", roleAuthorizer, err)
	}
	openErr := approvals.Open(ctx, tx, o)
	if openErr == nil {
		for _, step := range after {
			if err := step(ctx, tx); err != nil {
				t.Fatalf("in Open's transaction, after Open: %v", err)
			}
		}
	}
	if commit {
		if err := tx.Commit(ctx); err != nil && openErr == nil {
			t.Fatalf("commit Open's transaction: %v", err)
		}
	}
	return openErr
}

// mustOpen opens o and commits, and fails the test if Open fails.
func (e *env) mustOpen(t *testing.T, o approvals.Opening) uuid.UUID {
	t.Helper()
	if err := e.open(t, o, true); err != nil {
		t.Fatalf("Open with scene 4's opening: %v", err)
	}
	return o.ID
}

// openScene4 opens scene 4's approval, requested now, and commits.
func (e *env) openScene4(t *testing.T) uuid.UUID {
	t.Helper()
	return e.mustOpen(t, e.sceneFour(e.clock.Now()))
}

// response is what a handler answered.
type response struct {
	status int
	header http.Header
	body   []byte
}

// serve posts body to target through h. It doesn't touch t, so it can run from
// many goroutines at once.
func serve(ctx context.Context, h http.Handler, target string, header http.Header, body []byte) response {
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	for name, values := range header {
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	res := rec.Result()
	data, _ := io.ReadAll(res.Body) // a recorder's body never fails to read
	return response{status: res.StatusCode, header: res.Header, body: data}
}

func approvalPath(approval uuid.UUID, verb string) string {
	return "/api/v1/approvals/" + approval.String() + "/" + verb
}

func notificationPath(notification uuid.UUID, verb string) string {
	return "/api/v1/approval-notifications/" + notification.String() + "/" + verb
}

// consoleHeader is what the console's own page sends with a write, with s's
// session cookie when s isn't nil.
func consoleHeader(s *session) http.Header {
	h := http.Header{
		"Content-Type":   {"application/json"},
		"Sec-Fetch-Site": {"same-origin"},
		"Origin":         {publicURL},
	}
	if s != nil {
		h.Set("Cookie", sessionCookie+"="+s.cookie)
	}
	return h
}

// botHeader is what the bot sends, a server with no browser headers, with token
// as its bearer token when token isn't empty.
func botHeader(token string) http.Header {
	h := http.Header{"Content-Type": {"application/json"}}
	if token != "" {
		h.Set("Authorization", "Bearer "+token)
	}
	return h
}

// decide posts body to the console's approve or deny for an approval, as the
// console's page does, with s's session when s isn't nil.
func (e *env) decide(t *testing.T, verb string, approval uuid.UUID, s *session, body any) response {
	t.Helper()
	return serve(t.Context(), e.public, publicURL+approvalPath(approval, verb), consoleHeader(s), mustJSON(t, body))
}

// bot posts body to a notification's approve or deny on the internal listener.
func (e *env) bot(t *testing.T, verb string, notification uuid.UUID, header http.Header, body any) response {
	t.Helper()
	return serve(t.Context(), e.internal, internalURL+notificationPath(notification, verb), header, mustJSON(t, body))
}

// cardResponse is a CardResponse body: who answered, and the channel's refs.
func cardResponse(issuer, subject, answerRef, conversationRef string) map[string]any {
	return map[string]any{
		"approver":        map[string]any{"issuer": issuer, "subject": subject},
		"answerRef":       answerRef,
		"conversationRef": conversationRef,
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("encode a request body: %v", err)
	}
	return data
}

// wantProblem wants status and a Problem of type typ: application/problem+json
// whose type is typ. what names the request in the failure.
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
	if got := problemType(resp); got != typ {
		t.Errorf("%s: the %d's type is %q, want %q:\n%s", what, status, got, typ, resp.body)
	}
}

// problemType is the type of a Problem body, or "" when there's none.
func problemType(resp response) string {
	var body map[string]any
	if json.Unmarshal(resp.body, &body) != nil {
		return ""
	}
	return str(body["type"])
}

// wantSummary wants a 200 whose ApprovalSummary is the approval, with status,
// decided by the principal with that id and key, and decidedAt set. It returns
// decidedAt.
func wantSummary(t *testing.T, resp response, approval uuid.UUID, status string, by uuid.UUID, byKey string) time.Time {
	t.Helper()
	if resp.status != http.StatusOK {
		t.Fatalf("answered %d, want 200 with the approval:\n%s", resp.status, resp.body)
	}
	var body map[string]any
	if err := json.Unmarshal(resp.body, &body); err != nil {
		t.Fatalf("the 200's body is not a JSON object: %v\n%s", err, resp.body)
	}
	if id, ok := body["id"].(string); ok && !strings.EqualFold(id, approval.String()) {
		t.Errorf("the answer is approval %s, want %s", id, approval)
	}
	if body["status"] != status {
		t.Errorf("the answer's status is %v, want %s", body["status"], status)
	}
	if !refersTo(body["decidedBy"], by, byKey) {
		t.Errorf("the answer's decidedBy is %v, want %s (%s)", body["decidedBy"], byKey, by)
	}
	at, err := time.Parse(time.RFC3339Nano, str(body["decidedAt"]))
	if err != nil {
		t.Errorf("the answer's decidedAt is %v, want a time", body["decidedAt"])
	}
	return at
}

// refersTo reports whether v names the registry object with this id or key: v
// is the id or key itself, or an object one of whose values is. PrincipalRef,
// ResourceRef and RuleRef are AURO-64's, and this plan doesn't fix their fields.
func refersTo(v any, id uuid.UUID, key string) bool {
	match := func(s string) bool { return strings.EqualFold(s, id.String()) || s == key }
	switch ref := v.(type) {
	case string:
		return match(ref)
	case map[string]any:
		for _, value := range ref {
			if s, ok := value.(string); ok && match(s) {
				return true
			}
		}
	}
	return false
}

// wantInstant wants a JSON time to be at.
func wantInstant(t *testing.T, what string, v any, at time.Time) {
	t.Helper()
	got, err := time.Parse(time.RFC3339Nano, str(v))
	if err != nil {
		t.Errorf("%s is %v, want the time %s", what, v, at.Format(time.RFC3339))
		return
	}
	if !got.Equal(at) {
		t.Errorf("%s is %s, want %s", what, got.Format(time.RFC3339Nano), at.Format(time.RFC3339Nano))
	}
}

// lockedBuffer is the log capture: every handler and notifier here logs to it,
// as JSON lines.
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

// tail is the end of the log, for failure messages.
func (l *lockedBuffer) tail() string {
	out := l.String()
	if len(out) > 4000 {
		out = "..." + out[len(out)-4000:]
	}
	return out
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

// newID is a new UUIDv7, as Auro's ids are.
func newID() uuid.UUID {
	return uuid.Must(uuid.NewV7())
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand never returns an error
	return hex.EncodeToString(b)
}

// str is v when it's a string, and "" otherwise.
func str(v any) string {
	s, _ := v.(string)
	return s
}

func sorted(values []string) []string {
	out := slices.Clone(values)
	slices.Sort(out)
	return out
}
