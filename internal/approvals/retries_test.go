package approvals_test

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/authorizer"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/decisionlog"
	pol "github.com/Type-B-Digital/auro/internal/policy"
)

const (
	agentIssuer  = "urn:test:agents"
	personIssuer = "urn:test:people"
)

var jordan = approver

// retries is a seeded database with identities for the Applicant helper, the
// intake agent, Maya and Jordan, and Retries over a pool as auro_authorizer.
type retries struct {
	d  *dbtest.DB
	as *pgxpool.Pool
	rt *approvals.Retries
	at time.Time
}

func newRetries(t *testing.T) *retries {
	t.Helper()
	d := dbtest.New(t)
	d.Seed(t)
	for subject, principal := range map[string]uuid.UUID{
		"agent-subject-0005": applicantHelper, "agent-subject-0004": agent,
	} {
		identity(t, d, agentIssuer, subject, principal)
	}
	for subject, principal := range map[string]uuid.UUID{"person-subject-0001": maya, "person-subject-0002": jordan} {
		identity(t, d, personIssuer, subject, principal)
	}
	as := d.PoolAs(t, "auro_authorizer")
	return &retries{d: d, as: as, rt: approvals.NewRetries(as), at: time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC)}
}

func identity(t *testing.T, d *dbtest.DB, issuer, subject string, principal uuid.UUID) {
	t.Helper()
	if _, err := d.Pool.Exec(t.Context(), `
		INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
		VALUES (gen_random_uuid(), $1, $2, $3, 'vendor', 'seeded', now())`, principal, issuer, subject); err != nil {
		t.Fatal(err)
	}
}

// request is the Applicant helper, sent as an agent as the gateway sends it,
// writing to the case system for Maya.
func request() pol.Request {
	return pol.Request{
		EntryPoint: pol.EntryPointGateway, Kind: pol.KindDecision, Identification: pol.IdentificationSigned,
		Actor:      pol.Principal{Type: pol.PrincipalAgent, Issuer: agentIssuer, Subject: "agent-subject-0005"},
		OnBehalfOf: &pol.Principal{Type: pol.PrincipalPerson, Issuer: personIssuer, Subject: "person-subject-0001"},
		Action:     pol.ActionWrite,
		Resource:   &pol.Resource{Type: pol.ResourceSystem, Key: "case-system"},
	}
}

// approval inserts an approval for the Applicant helper writing to the case
// system for person, as the registry would leave it. A status of approved
// also gets a live token, valid until tokenUntil.
func (r *retries) approval(t *testing.T, status string, person *uuid.UUID, tokenUntil time.Time) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	if _, err := r.d.Pool.Exec(t.Context(), `
		INSERT INTO approvals.approval (id, status, requested_at, expires_at, actor_id, on_behalf_of_id, action, resource_id,
		                                rule_id, policy_id, apply_id, pending_decision_id, created_at, updated_at)
		VALUES ($1, $2, $3, $3::timestamptz + interval '1 day', $4, $5, 'write', $6, $7, $8, $9, gen_random_uuid(), $3, $3)`,
		id, status, r.at.Add(-time.Hour), applicantHelper, person, resource, rule, policy, apply); err != nil {
		t.Fatal(err)
	}
	if status == "approved" {
		if _, err := r.d.Pool.Exec(t.Context(), `
			INSERT INTO approvals.token (id, approval_id, token_hash, issued_at, expires_at)
			VALUES (gen_random_uuid(), $1, $2, $3, $4)`, id, approvals.TokenHash(id), r.at.Add(-time.Minute), tokenUntil); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func (r *retries) live() time.Time { return r.at.Add(approvals.RetryWindow) }

// resolved is what Append would hand Consume and Open for request().
func resolved() decisionlog.Resolved {
	m, res, ru, po := maya, resource, rule, policy
	return decisionlog.Resolved{Actor: applicantHelper, OnBehalfOf: &m, Resource: &res, WinningRule: &ru, WinningPolicy: &po}
}

func TestRetriesCheck(t *testing.T) {
	r := newRetries(t)
	m := maya
	id := r.approval(t, "approved", &m, r.live())

	for name, token := range map[string]string{
		"the approval's id": id.String(), "the approval's id in upper case": strings.ToUpper(id.String()),
	} {
		if got, err := r.rt.Check(t.Context(), pol.Token(token), request(), r.at); err != nil || got != id {
			t.Errorf("%s: got %s and %v, want %s", name, got, err, id)
		}
	}

	refused := map[string]struct {
		token string
		edit  func(*pol.Request)
	}{
		"not an id":          {token: "tok-0001"},
		"the urn form":       {token: "urn:uuid:" + id.String()},
		"the braced form":    {token: "{" + id.String() + "}"},
		"an id that's not":   {token: uuid.Must(uuid.NewV7()).String()},
		"another actor":      {token: id.String(), edit: func(q *pol.Request) { q.Actor.Subject = "agent-subject-0004" }},
		"another person":     {token: id.String(), edit: func(q *pol.Request) { q.OnBehalfOf.Subject = "person-subject-0002" }},
		"no person":          {token: id.String(), edit: func(q *pol.Request) { q.OnBehalfOf = nil }},
		"an unseen person":   {token: id.String(), edit: func(q *pol.Request) { q.OnBehalfOf.Subject = "person-subject-never" }},
		"an unseen actor":    {token: id.String(), edit: func(q *pol.Request) { q.Actor.Subject = "agent-subject-never" }},
		"another action":     {token: id.String(), edit: func(q *pol.Request) { q.Action = pol.ActionRead }},
		"another resource":   {token: id.String(), edit: func(q *pol.Request) { q.Resource.Key = "applicant-files" }},
		"no resource":        {token: id.String(), edit: func(q *pol.Request) { q.Resource = nil }},
		"an unseen resource": {token: id.String(), edit: func(q *pol.Request) { q.Resource.Key = "no-such-system" }},
	}
	for name, c := range refused {
		q := request()
		if c.edit != nil {
			c.edit(&q)
		}
		if _, err := r.rt.Check(t.Context(), pol.Token(c.token), q, r.at); !errors.Is(err, authorizer.ErrTokenInvalid) {
			t.Errorf("%s: got %v, want ErrTokenInvalid", name, err)
		}
	}

	t.Run("an unseen person never matches an approval with no person", func(t *testing.T) {
		alone := r.approval(t, "approved", nil, r.live())
		q := request()
		q.OnBehalfOf.Subject = "person-subject-never"
		if _, err := r.rt.Check(t.Context(), pol.Token(alone.String()), q, r.at); !errors.Is(err, authorizer.ErrTokenInvalid) {
			t.Errorf("got %v, want ErrTokenInvalid", err)
		}
	})
	t.Run("an expired token, and approvals that aren't approved", func(t *testing.T) {
		expired := r.approval(t, "approved", &m, r.at.Add(-time.Second))
		for name, a := range map[string]uuid.UUID{"expired": expired, "pending": r.approval(t, "pending", &m, time.Time{}),
			"denied": r.approval(t, "denied", &m, time.Time{})} {
			if _, err := r.rt.Check(t.Context(), pol.Token(a.String()), request(), r.at); !errors.Is(err, authorizer.ErrTokenInvalid) {
				t.Errorf("%s: got %v, want ErrTokenInvalid", name, err)
			}
		}
	})
}

func TestRetriesFind(t *testing.T) {
	m := maya
	t.Run("one approved fits", func(t *testing.T) {
		r := newRetries(t)
		id := r.approval(t, "approved", &m, r.live())
		if fit, err := r.rt.Find(t.Context(), request(), r.at); err != nil || fit != (authorizer.Fit{Approved: 1, Approval: id}) {
			t.Errorf("got %+v and %v, want one fit, %s", fit, err, id)
		}
	})
	t.Run("two approved fit, and one waits", func(t *testing.T) {
		r := newRetries(t)
		r.approval(t, "approved", &m, r.live())
		r.approval(t, "approved", &m, r.live())
		waiting := r.approval(t, "pending", &m, time.Time{})
		if fit, err := r.rt.Find(t.Context(), request(), r.at); err != nil || fit.Approved != 2 || fit.Waiting != waiting || fit.Approval != uuid.Nil {
			t.Errorf("got %+v and %v, want two fits and %s waiting", fit, err, waiting)
		}
	})
	t.Run("a waiting approval, and one past its expiry", func(t *testing.T) {
		r := newRetries(t)
		waiting := r.approval(t, "pending", &m, time.Time{})
		if fit, err := r.rt.Find(t.Context(), request(), r.at); err != nil || fit != (authorizer.Fit{Waiting: waiting}) {
			t.Errorf("got %+v and %v, want %s waiting", fit, err, waiting)
		}
		if fit, err := r.rt.Find(t.Context(), request(), r.at.Add(48*time.Hour)); err != nil || fit != (authorizer.Fit{}) {
			t.Errorf("two days later: got %+v and %v, want nothing", fit, err)
		}
	})
	t.Run("a person nobody has seen fits nothing", func(t *testing.T) {
		r := newRetries(t)
		r.approval(t, "approved", nil, r.live())
		r.approval(t, "pending", nil, time.Time{})
		q := request()
		q.OnBehalfOf.Subject = "person-subject-never"
		if fit, err := r.rt.Find(t.Context(), q, r.at); err != nil || fit != (authorizer.Fit{}) {
			t.Errorf("got %+v and %v, want nothing", fit, err)
		}
	})
}

func TestRetriesConsume(t *testing.T) {
	m := maya
	consume := func(r *retries, ids decisionlog.Resolved, a pol.Action, approval uuid.UUID) error {
		return pgx.BeginFunc(t.Context(), r.as, func(tx pgx.Tx) error {
			return r.rt.Consume(t.Context(), tx, ids, a, approval, uuid.Must(uuid.NewV7()), r.at)
		})
	}

	t.Run("once, even by two at once", func(t *testing.T) {
		r := newRetries(t)
		for range 10 {
			id := r.approval(t, "approved", &m, r.live())
			var wg sync.WaitGroup
			errs := make([]error, 2)
			for i := range errs {
				wg.Go(func() { errs[i] = consume(r, resolved(), pol.ActionWrite, id) })
			}
			wg.Wait()
			won := 0
			for _, err := range errs {
				switch {
				case err == nil:
					won++
				case !errors.Is(err, authorizer.ErrTokenInvalid):
					t.Fatalf("got %v, want ErrTokenInvalid for the loser", err)
				}
			}
			if won != 1 {
				t.Fatalf("%d of two Consumes used the token, want one", won)
			}
		}
	})
	t.Run("against the row's ids", func(t *testing.T) {
		r := newRetries(t)
		id := r.approval(t, "approved", &m, r.live())
		j, other := jordan, uuid.MustParse("5eed0400-0000-4000-8000-000000000003")
		for name, ids := range map[string]func() decisionlog.Resolved{
			"another person":   func() decisionlog.Resolved { x := resolved(); x.OnBehalfOf = &j; return x },
			"another resource": func() decisionlog.Resolved { x := resolved(); x.Resource = &other; return x },
			"no resource":      func() decisionlog.Resolved { x := resolved(); x.Resource = nil; return x },
		} {
			if err := consume(r, ids(), pol.ActionWrite, id); !errors.Is(err, authorizer.ErrTokenInvalid) {
				t.Errorf("%s: got %v, want ErrTokenInvalid", name, err)
			}
		}
		if err := consume(r, resolved(), pol.ActionRead, id); !errors.Is(err, authorizer.ErrTokenInvalid) {
			t.Errorf("another action: got %v, want ErrTokenInvalid", err)
		}
		if err := consume(r, resolved(), pol.ActionWrite, id); err != nil {
			t.Errorf("the binding: got %v, want the token used", err)
		}
	})
}

func TestRetriesOpen(t *testing.T) {
	r := newRetries(t)
	opening := func() authorizer.Opening {
		return authorizer.Opening{
			ID: uuid.Must(uuid.NewV7()), At: r.at, Action: pol.ActionWrite, Approvers: "finance-leads", Expires: 24 * time.Hour,
			Decision: pol.Decision{ID: uuid.Must(uuid.NewV7()), Result: pol.ResultPending, Reason: reason, ApplyID: apply},
		}
	}
	exists := func(id uuid.UUID) bool {
		var ok bool
		if err := r.d.Pool.QueryRow(t.Context(), `SELECT EXISTS (SELECT FROM approvals.approval WHERE id = $1)`, id).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	open := func(ids decisionlog.Resolved, o authorizer.Opening, commit bool) error {
		tx, err := r.as.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		openErr := r.rt.Open(t.Context(), tx, ids, o)
		if commit && openErr == nil {
			if err := tx.Commit(t.Context()); err != nil {
				t.Fatal(err)
			}
			return nil
		}
		_ = tx.Rollback(t.Context())
		return openErr
	}

	t.Run("bound to the row's ids, and rolled back with it", func(t *testing.T) {
		o := opening()
		if err := open(resolved(), o, true); err != nil || !exists(o.ID) {
			t.Fatalf("got %v, want the approval written", err)
		}
		var actor, person, res uuid.UUID
		var pending uuid.UUID
		if err := r.d.Pool.QueryRow(t.Context(), `SELECT actor_id, on_behalf_of_id, resource_id, pending_decision_id FROM approvals.approval WHERE id = $1`,
			o.ID).Scan(&actor, &person, &res, &pending); err != nil {
			t.Fatal(err)
		}
		if actor != applicantHelper || person != maya || res != resource || pending != o.Decision.ID {
			t.Errorf("opened for %s, %s, %s and decision %s", actor, person, res, pending)
		}
		rolled := opening()
		if err := open(resolved(), rolled, false); err != nil || exists(rolled.ID) {
			t.Errorf("got %v, and the rolled-back approval exists: %t", err, exists(rolled.ID))
		}
	})
	t.Run("no resource, rule or policy to bind it to", func(t *testing.T) {
		for name, edit := range map[string]func(*decisionlog.Resolved){
			"resource": func(x *decisionlog.Resolved) { x.Resource = nil },
			"rule":     func(x *decisionlog.Resolved) { x.WinningRule = nil },
			"policy":   func(x *decisionlog.Resolved) { x.WinningPolicy = nil },
		} {
			ids, o := resolved(), opening()
			edit(&ids)
			if err := open(ids, o, true); err == nil || exists(o.ID) {
				t.Errorf("no %s: got %v, want an error and nothing written", name, err)
			}
		}
	})
	t.Run("nobody left to decide", func(t *testing.T) {
		o := opening()
		o.Approvers = "no-such-group"
		if err := open(resolved(), o, true); !errors.Is(err, authorizer.ErrNoApprovers) || exists(o.ID) {
			t.Errorf("got %v, want authorizer.ErrNoApprovers and nothing written", err)
		}
	})
}
