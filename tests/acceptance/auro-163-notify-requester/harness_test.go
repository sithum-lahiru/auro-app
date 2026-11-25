//go:build acceptance

// Package notifyrequester holds the locked acceptance tests of AURO-163's
// approvals scenarios, written from the plan before any code exists (ADR-007,
// ADR-008). design.md's test strategy fixes what they cover, and they reach the
// registry's side of approvals as AURO-28's locked harness does:
//
//   - approvals.Open as auro_authorizer, inside a transaction the test owns, on a
//     dbtest database loaded with the Northwind seed.
//   - The console's approve and deny through api.NewHandler, and the bot's
//     through api.NewInternalHandler with Config.TeamsBot set, both on
//     &api.Server{ApprovalService: approvals.NewService(pool, clock)} with a fake
//     clock. Sessions come from auth.New over auth.NewPostgres, with an
//     authtest.Issuer that signs the seed's people in under their seeded
//     identities, so each session is the seeded person's.
//   - The notifier through approvals.Notifier.Once, with a teamsbot.Client
//     pointed at an httptest stub of the bot as both its Sender and its Teller,
//     as cmd/registry/config.go sets them (design.md, "Go: internal/approvals").
//     "no teller" takes the Teller away. Scenarios count ticks, never wall time,
//     and two Notifiers on one database stand for two replicas.
//   - Plain SQL through dbtest's Pool, the container's superuser, to arrange and
//     read state. Nothing here imports cmd/registry.
//
// "Maya's approval" is opened as Demo 1's pending beat opens it (the preamble of
// specs/approvals/spec.md's delta): the Applicant helper acting for Maya Chen,
// call on case-system.update-case, under case-updates-need-approval, with
// finance-leads as its approvers, so Jordan Blake is in its pool. The case
// system's update_case tool and that gate are added as AURO-30's locked harness
// adds them, unless the seed already holds them.
//
// Each Test is one requirement of specs/approvals/spec.md's delta, and each
// subtest is one of its scenarios, by name. The scenarios marked "(unit test)"
// are the implementer's, and aren't here. The data-model delta's scenarios are in
// ./datamodel and the tool-access delta's in ./pendingreason, so each compiles
// with the sub PR that verifies it (tasks.md, 1.2 and 1.4). This package needs
// Notifier.Teller and teamsbot.Client's Tell, so it compiles from group 2.
package notifyrequester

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
// listener say they are going; the handler is called directly. cardPublicURL is
// the notifier's PublicURL, Northwind's and fictional.
const (
	publicURL     = "http://127.0.0.1:8080"
	internalURL   = "http://127.0.0.1:8081"
	sessionCookie = "auro_session"
	cardPublicURL = "https://auro.northwind.test"
)

// issuerURL is the fictional issuer the seed puts its people under, through
// auro.seed_issuer, and the one the fake issuer signs them in with.
const issuerURL = "https://id.northwind.test/realms/auro"

// The registry keys the scenarios name: the seed's, and AURO-107's tool and gate.
const (
	keyIntakeAgent     = "intake-agent"
	keyApplicantHelper = "applicant-helper"
	keyMaya            = "maya.chen"
	keyJordan          = "jordan.blake"
	keyPriya           = "priya.nair"
	keyCaseSystem      = "case-system"
	keyWritesGate      = "case-writes-need-approval"
	keyUpdatesGate     = "case-updates-need-approval"
	keyUpdateCase      = "case-system.update-case"
)

// The case system's update_case tool, as its connector names it.
const (
	toolConnector  = "case-system"
	toolUpdateCase = "update_case"
)

// Maya's approval and scene 4's, as their gates open them, and how long an
// approved call has to ask again (RetryWindow).
const (
	gateApprovers = "finance-leads"
	gateExpires   = 24 * time.Hour
	retryWindow   = 15 * time.Minute

	mayaAction = "call"
	mayaReason = "Waiting for approval under case-updates-need-approval in the Privacy Act starter."

	sceneAction = "write"
	sceneReason = "Writes to the case system need a Finance lead's approval."
)

// fakeClock is the clock every Service here reads, so every recorded time, every
// expiry check, the retry window and the notifier's backoff move only when a test
// moves it.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// env is one migrated database with the Northwind seed, and the registry's side
// of approvals built on it as AURO-28's harness builds it.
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
// issuerURL, and AURO-107's update_case tool and gate unless the seed has them.
func newSeededDB(t *testing.T) *dbtest.DB {
	t.Helper()
	d := dbtest.New(t)
	setSeedIssuer(t, d, issuerURL)
	d.Seed(t)
	addUpdateCase(t, d)
	addUpdatesGate(t, d)
	return d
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

// newPool is a pool of its own on the registry's login.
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
// creates at start-up when AURO_TEAMS_BOT_TOKEN_SHA256 is set. It returns its id.
func addBotPrincipal(t *testing.T, d *dbtest.DB) uuid.UUID {
	t.Helper()
	mustExec(t, d, `
		INSERT INTO registry.principal (id, type, key, display_name, source, status, created_at, updated_at)
		VALUES ($1, 'app', 'teams-bot', 'Northwind Teams bot', 'declared', 'active', now(), now())
		ON CONFLICT (key) DO NOTHING`, newID().String())
	return queryID(t, d, `SELECT id::text FROM registry.principal WHERE key = 'teams-bot'`)
}

// seedIDs are the ids of the registry rows the scenarios name.
type seedIDs struct {
	intakeAgent, applicantHelper uuid.UUID
	maya, jordan, priya          uuid.UUID
	caseSystem, updateCase       uuid.UUID
	writesRule, writesPolicy     uuid.UUID
	updatesRule, updatesPolicy   uuid.UUID
	apply                        uuid.UUID
}

func readSeedIDs(t *testing.T, d *dbtest.DB) seedIDs {
	t.Helper()
	principal := func(key string) uuid.UUID {
		return queryID(t, d, `SELECT id::text FROM registry.principal WHERE key = $1::text`, key)
	}
	rule := func(key string) uuid.UUID {
		return queryID(t, d, `SELECT id::text FROM registry.rule WHERE key = $1::text`, key)
	}
	return seedIDs{
		intakeAgent:     principal(keyIntakeAgent),
		applicantHelper: principal(keyApplicantHelper),
		maya:            principal(keyMaya),
		jordan:          principal(keyJordan),
		priya:           principal(keyPriya),
		caseSystem: queryID(t, d, `
			SELECT id::text FROM registry.resource WHERE type::text = 'system' AND key = $1::text`, keyCaseSystem),
		updateCase: queryID(t, d, `
			SELECT id::text FROM registry.resource WHERE type::text = 'tool' AND key = $1::text`, keyUpdateCase),
		writesRule:    rule(keyWritesGate),
		writesPolicy:  packOf(t, d, keyWritesGate),
		updatesRule:   rule(keyUpdatesGate),
		updatesPolicy: packOf(t, d, keyUpdatesGate),
		apply: queryID(t, d, `
			SELECT id::text FROM registry.apply WHERE status = 'applied' ORDER BY started_at DESC LIMIT 1`),
	}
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

// identities are every identity a principal holds, as "issuer subject", sorted.
func (e *env) identities(t *testing.T, principal uuid.UUID) []string {
	t.Helper()
	return sorted(allStrings(t, e.db, `
		SELECT issuer || ' ' || subject FROM registry.principal_identity WHERE principal_id = $1`,
		principal.String()))
}

// mayasOpening is Maya's approval, requested at at, with new ids.
func (e *env) mayasOpening(at time.Time) approvals.Opening {
	resource := e.ids.updateCase
	maya := e.ids.maya
	return approvals.Opening{
		ID:                newID(),
		PendingDecisionID: newID(),
		RequestedAt:       at,
		Approvers:         gateApprovers,
		Expires:           gateExpires,
		ActorID:           e.ids.applicantHelper,
		OnBehalfOfID:      &maya,
		Action:            mayaAction,
		ResourceID:        &resource,
		RuleID:            e.ids.updatesRule,
		PolicyID:          e.ids.updatesPolicy,
		ApplyID:           e.ids.apply,
		Reason:            mayaReason,
	}
}

// sceneFour is scene 4's approval, the intake agent's, which acts for nobody,
// requested at at, with new ids.
func (e *env) sceneFour(at time.Time) approvals.Opening {
	resource := e.ids.caseSystem
	return approvals.Opening{
		ID:                newID(),
		PendingDecisionID: newID(),
		RequestedAt:       at,
		Approvers:         gateApprovers,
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

// open runs approvals.Open as auro_authorizer in a transaction the test owns,
// then each step after it in the same transaction, and commits.
func (e *env) open(t *testing.T, o approvals.Opening, after ...func(context.Context, pgx.Tx) error) uuid.UUID {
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
	if err := approvals.Open(ctx, tx, o); err != nil {
		t.Fatalf("setup: Open: %v", err)
	}
	for _, step := range after {
		if err := step(ctx, tx); err != nil {
			t.Fatalf("setup: in Open's transaction, after Open: %v", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("setup: commit Open's transaction: %v", err)
	}
	if !slices.Contains(e.approvers(t, o.ID), e.ids.jordan.String()) {
		t.Fatalf("setup: Jordan Blake, %s, isn't in the pool of approval %s: %q", e.ids.jordan, o.ID, e.approvers(t, o.ID))
	}
	return o.ID
}

// openMaya opens Maya's approval, requested now, and commits.
func (e *env) openMaya(t *testing.T) uuid.UUID {
	t.Helper()
	return e.open(t, e.mayasOpening(e.clock.Now()))
}

// response is what a handler answered.
type response struct {
	status int
	header http.Header
	body   []byte
}

// serve posts body to target through h.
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
// session cookie.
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
// as its bearer token.
func botHeader(token string) http.Header {
	return http.Header{"Content-Type": {"application/json"}, "Authorization": {"Bearer " + token}}
}

// decide posts body to the console's approve or deny for an approval, as the
// console's page does, with s's session.
func (e *env) decide(t *testing.T, verb string, approval uuid.UUID, s *session, body any) response {
	t.Helper()
	return serve(t.Context(), e.public, publicURL+approvalPath(approval, verb), consoleHeader(s), mustJSON(t, body))
}

// approve is Jordan approving in the console, with note when it isn't empty. It
// wants the approval approved by Jordan Blake, and returns decidedAt.
func (e *env) approve(t *testing.T, approval uuid.UUID, jordan *session, note string) time.Time {
	t.Helper()
	return wantSummary(t, e.decide(t, "approve", approval, jordan, noteBody(note)), approval, "approved", e.ids.jordan, keyJordan)
}

// deny is Jordan denying in the console, as approve is.
func (e *env) deny(t *testing.T, approval uuid.UUID, jordan *session, note string) time.Time {
	t.Helper()
	return wantSummary(t, e.decide(t, "deny", approval, jordan, noteBody(note)), approval, "denied", e.ids.jordan, keyJordan)
}

func noteBody(note string) map[string]any {
	if note == "" {
		return map[string]any{}
	}
	return map[string]any{"note": note}
}

// bot posts body to a notification's approve or deny on the internal listener,
// with the bot's token.
func (e *env) bot(t *testing.T, verb string, notification uuid.UUID, body any) response {
	t.Helper()
	return serve(t.Context(), e.internal, internalURL+notificationPath(notification, verb), botHeader(e.botToken), mustJSON(t, body))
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

// wantProblem wants status and a Problem of type typ.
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

// wantSummary wants a 200 whose ApprovalSummary is the approval, with status,
// decided by the principal with that id and key, and decidedAt set. It returns
// decidedAt.
func wantSummary(t *testing.T, resp response, approval uuid.UUID, status string, by uuid.UUID, byKey string) time.Time {
	t.Helper()
	if resp.status != http.StatusOK {
		t.Fatalf("setup: the decision answered %d, want 200 with the approval:\n%s", resp.status, resp.body)
	}
	var body map[string]any
	if err := json.Unmarshal(resp.body, &body); err != nil {
		t.Fatalf("setup: the 200's body is not a JSON object: %v\n%s", err, resp.body)
	}
	if id, ok := body["id"].(string); ok && !strings.EqualFold(id, approval.String()) {
		t.Fatalf("setup: the answer is approval %s, want %s", id, approval)
	}
	if body["status"] != status {
		t.Fatalf("setup: the answer's status is %v, want %s", body["status"], status)
	}
	if !refersTo(body["decidedBy"], by, byKey) {
		t.Fatalf("setup: the answer's decidedBy is %v, want %s (%s)", body["decidedBy"], byKey, by)
	}
	at, err := time.Parse(time.RFC3339Nano, str(body["decidedAt"]))
	if err != nil {
		t.Fatalf("setup: the answer's decidedAt is %v, want a time", body["decidedAt"])
	}
	return at
}

// refersTo reports whether v names the registry object with this id or key: v
// is the id or key itself, or an object one of whose values is.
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

// lockedBuffer is a log capture, as JSON lines.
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
