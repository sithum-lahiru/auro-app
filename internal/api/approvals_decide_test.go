package api_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/api"
	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/auth"
	"github.com/Type-B-Digital/auro/internal/auth/authtest"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/identity"
	reg "github.com/Type-B-Digital/auro/internal/registry"
)

// The seed's people, and what scene 4's approval refers to.
var (
	seedMaya     = uuid.MustParse("5eed0100-0000-4000-8000-000000000001")
	seedJordan   = uuid.MustParse("5eed0100-0000-4000-8000-000000000002")
	seedPriya    = uuid.MustParse("5eed0100-0000-4000-8000-000000000003")
	seedAgent    = uuid.MustParse("5eed0100-0000-4000-8000-000000000004")
	seedResource = uuid.MustParse("5eed0400-0000-4000-8000-000000000004")
	seedRule     = uuid.MustParse("5eed0700-0000-4000-8000-000000000005")
	seedPolicy   = uuid.MustParse("5eed0800-0000-4000-8000-000000000001")
	seedApply    = uuid.MustParse("5eed0b00-0000-4000-8000-000000000001")
)

// deciding is a registry on a seeded database, whose sessions are the seed's
// people, as a real sign-in makes them.
type deciding struct {
	*fixture
	d          *dbtest.DB
	authorizer *pgxpool.Pool
	// internal is the internal listener's handler, with botToken as the Teams
	// bot's token and botID as its principal.
	internal http.Handler
	botToken string
	botID    uuid.UUID
}

func newDeciding(t *testing.T) *deciding {
	t.Helper()
	d := dbtest.New(t)
	d.Seed(t)
	registry := d.PoolAs(t, "auro_registry")
	f := &fixture{
		issuer: &authtest.Issuer{EndSession: "https://issuer.northwind.test/logout"},
		logs:   &bytes.Buffer{},
	}
	f.svc = auth.New(auth.NewPostgres(registry), f.issuer, publicURL)
	botID, err := reg.EnsureTeamsBot(t.Context(), registry)
	if err != nil {
		t.Fatal(err)
	}
	const botToken = "northwind-teams-bot-token"
	cfg := api.Config{
		PublicURL: publicURL, IssuerURL: "https://issuer.northwind.test", Logger: slog.New(slog.NewJSONHandler(f.logs, nil)),
		TeamsBot: &api.BotToken{SHA256: sha256.Sum256([]byte(botToken)), PrincipalID: botID},
	}
	srv := &api.Server{Approvals: approvals.NewReader(registry), ApprovalService: approvals.NewService(registry, nil)}
	f.h = api.NewHandler(cfg, f.svc, srv)
	return &deciding{
		fixture: f, d: d, authorizer: d.PoolAs(t, "auro_authorizer"),
		internal: api.NewInternalHandler(cfg, srv), botToken: botToken, botID: botID,
	}
}

// as signs in one of the seed's people, through their seeded identity, with
// these roles.
func (e *deciding) as(t *testing.T, person uuid.UUID, roles ...string) *browser {
	t.Helper()
	var c identity.Claims
	err := e.d.Pool.QueryRow(t.Context(), `
		SELECT i.issuer, i.subject, p.display_name FROM registry.principal_identity i
		JOIN registry.principal p ON p.id = i.principal_id WHERE i.principal_id = $1`, person).
		Scan(&c.Issuer, &c.Subject, &c.Name)
	if err != nil {
		t.Fatal(err)
	}
	c.HasName = true
	e.issuer.Claims = c
	b := e.browser()
	b.signIn(t, roles...)
	return b
}

// open opens scene 4's approval as the Authorizer does, requested at, with the
// gate's 24 hours to decide.
func (e *deciding) open(t *testing.T, at time.Time) uuid.UUID {
	t.Helper()
	r := seedResource
	o := approvals.Opening{
		ID: uuid.Must(uuid.NewV7()), PendingDecisionID: uuid.Must(uuid.NewV7()), RequestedAt: at,
		Approvers: "finance-leads", Expires: 24 * time.Hour, ActorID: seedAgent, Action: "write",
		ResourceID: &r, RuleID: seedRule, PolicyID: seedPolicy, ApplyID: seedApply,
		Reason: "Writes to the case system need a Finance lead's approval.",
	}
	tx, err := e.authorizer.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := approvals.Open(t.Context(), tx, o); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	return o.ID
}

// post is a decision from the console's own page, as b, or with no session
// when b is nil.
func (e *deciding) post(b *browser, path, body string, header http.Header) *http.Response {
	h := http.Header{"Sec-Fetch-Site": {"same-origin"}}
	for name, values := range header {
		h[name] = values
	}
	return e.send(b, http.MethodPost, path, h, body)
}

func (e *deciding) status(t *testing.T, approval uuid.UUID) string {
	t.Helper()
	var s string
	if err := e.d.Pool.QueryRow(t.Context(), `SELECT status FROM approvals.approval WHERE id = $1`, approval).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func approvePath(id uuid.UUID) string { return "/api/v1/approvals/" + id.String() + "/approve" }
func denyPath(id uuid.UUID) string    { return "/api/v1/approvals/" + id.String() + "/deny" }

func wantRefused(t *testing.T, what string, resp *http.Response, status int, typ string) {
	t.Helper()
	gotStatus, gotType := problemType(t, resp)
	if gotStatus != status || gotType != typ {
		t.Errorf("%s: answered %d %q, want %d %q", what, gotStatus, gotType, status, typ)
	}
}

func TestApproveAndDenyInTheConsole(t *testing.T) {
	e := newDeciding(t)
	now := time.Now().UTC()
	jordan := e.as(t, seedJordan, "approver")
	maya := e.as(t, seedMaya, "admin")
	priya := e.as(t, seedPriya, "auditor")

	t.Run("Jordan approves", func(t *testing.T) {
		id := e.open(t, now)
		resp := e.post(jordan, approvePath(id), `{}`, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("answered %d: %s", resp.StatusCode, body(t, resp))
		}
		var s struct {
			ID        uuid.UUID `json:"id"`
			Status    string    `json:"status"`
			DecidedBy struct {
				ID uuid.UUID `json:"id"`
			} `json:"decidedBy"`
			DecidedAt *time.Time `json:"decidedAt"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
			t.Fatal(err)
		}
		if s.ID != id || s.Status != "approved" || s.DecidedBy.ID != seedJordan || s.DecidedAt == nil {
			t.Errorf("the answer is %+v, want %s approved by Jordan Blake, with decidedAt", s, id)
		}
		var tokens int
		if err := e.d.Pool.QueryRow(t.Context(), `SELECT count(*) FROM approvals.token WHERE approval_id = $1`, id).Scan(&tokens); err != nil || tokens != 1 {
			t.Errorf("%d token rows (%v), want 1", tokens, err)
		}
	})

	t.Run("Jordan denies, with a note, which isn't logged", func(t *testing.T) {
		const note = "canary-note-api-41"
		id := e.open(t, now)
		resp := e.post(jordan, denyPath(id), `{"note": "`+note+`"}`, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("answered %d: %s", resp.StatusCode, body(t, resp))
		}
		if s := e.status(t, id); s != "denied" {
			t.Errorf("status is %q, want denied", s)
		}
		if strings.Contains(e.logs.String(), note) {
			t.Error("the log holds the note")
		}
	})

	t.Run("each decision logs approvals.decided", func(t *testing.T) {
		id := e.open(t, now)
		if resp := e.post(jordan, approvePath(id), `{}`, nil); resp.StatusCode != http.StatusOK {
			t.Fatalf("answered %d", resp.StatusCode)
		}
		var found int
		for _, line := range e.events(t, "approvals.decided") {
			if line["approval_id"] != id.String() {
				continue
			}
			found++
			if line["status"] != "approved" || line["decided_by"] != seedJordan.String() || line["channel"] != "console" {
				t.Errorf("the line is %v, want status approved, decided_by Jordan Blake and channel console", line)
			}
		}
		if found != 1 {
			t.Errorf("%d approvals.decided lines for the approval, want 1", found)
		}
	})

	// The status table, row by row. Each row's request would also fail every
	// later row, so the first check that fails is the one that answers.
	t.Run("the status table, in order", func(t *testing.T) {
		pending := e.open(t, now)
		decided := e.open(t, now)
		if resp := e.post(jordan, denyPath(decided), `{}`, nil); resp.StatusCode != http.StatusOK {
			t.Fatalf("setup: deny answered %d", resp.StatusCode)
		}
		lapsed := e.open(t, now.Add(-25*time.Hour)) // pending, past its expiry
		missing := uuid.Must(uuid.NewV7())
		tooLong := `{"note": "` + strings.Repeat("n", 501) + `"}`

		for _, c := range []struct {
			what   string
			b      *browser
			path   string
			body   string
			header http.Header
			status int
			typ    string
		}{
			{"1. no session, with a note too long", nil, approvePath(pending), tooLong, nil, 401, "no-session"},
			{"1. a bearer token beside Jordan's session", jordan, approvePath(pending), `{}`, http.Header{"Authorization": {"Bearer northwind-bot"}}, 401, "no-session"},
			{"2. an auditor with a note too long", priya, approvePath(pending), tooLong, nil, 400, "invalid-request"},
			{"2. an auditor with a malformed id", priya, "/api/v1/approvals/not-a-uuid/approve", `{}`, nil, 400, "invalid-request"},
			{"3. an auditor on no such approval", priya, approvePath(missing), `{}`, nil, 403, "no-role"},
			{"4. an admin outside the pool, on no such approval", maya, approvePath(missing), `{}`, nil, 404, "not-found"},
			{"5. an admin outside the pool, on a decided approval", maya, approvePath(decided), `{}`, nil, 403, "not-an-approver"},
			{"5. an admin outside the pool, on a lapsed approval", maya, denyPath(lapsed), `{}`, nil, 403, "not-an-approver"},
			{"6. Jordan, on a decided approval", jordan, approvePath(decided), `{}`, nil, 409, "already-decided"},
			{"7. Jordan, on a lapsed approval", jordan, approvePath(lapsed), `{}`, nil, 409, "expired"},
		} {
			wantRefused(t, c.what, e.post(c.b, c.path, c.body, c.header), c.status, c.typ)
		}
		if s := e.status(t, pending); s != "pending" {
			t.Errorf("the pending approval is %q after every refusal, want pending", s)
		}
	})
}
