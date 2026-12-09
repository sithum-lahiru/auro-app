//go:build acceptance

package approvalsstatusindex

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// The large table's shape, from the first scenario's GIVEN.
const (
	largeApprovals = 200_000
	largePending   = 200
	pageSize       = 50
)

// largeReason is the reason every approval the large table adds keeps for its
// card.
const largeReason = "Updating a case needs a Finance lead's approval."

// Requirement: Pending reads use the index on a large table.
//
// Every subtest uses the one large table the first scenario sets up.
func TestPendingReadsUseTheIndexOnALargeTable(t *testing.T) {
	l := newLargeTable(t)

	t.Run("the Pending list reads the index", func(t *testing.T) {
		p := explain(t, l.registry, "ListApprovals", l.pendingTab(false, l.at, uuid.Nil.String()))
		wantReadThrough(t, "ListApprovals", p, pendingIndex, "Index Scan", "Index Only Scan")
		wantNoSeqScan(t, "ListApprovals", p)
		wantNoSort(t, "ListApprovals", p)
	})

	t.Run("the next Pending page reads the index", func(t *testing.T) {
		// The 50th pending approval in the list's order is the last of the first
		// page, so its requested_at and id are the second page's after values.
		var afterAt time.Time
		var afterID string
		if err := l.db.Pool.QueryRow(t.Context(), `
			SELECT requested_at, id::text FROM approvals.approval
			WHERE status = 'pending'
			ORDER BY requested_at DESC, id DESC
			OFFSET $1::int LIMIT 1`, pageSize-1).Scan(&afterAt, &afterID); err != nil {
			t.Fatalf("setup: read the %dth pending approval: %v", pageSize, err)
		}
		p := explain(t, l.registry, "ListApprovals", l.pendingTab(true, afterAt, afterID))
		wantReadThrough(t, "ListApprovals", p, pendingIndex, "Index Scan", "Index Only Scan")
		wantNoSeqScan(t, "ListApprovals", p)
		wantNoSort(t, "ListApprovals", p)
	})

	t.Run("the waiting count reads the index", func(t *testing.T) {
		// The tile counts status = 'pending' (AURO-162, decision 6). at is there
		// in case the query takes a clock reading, and is left out if it doesn't.
		p := explain(t, l.registry, "CountPending", map[string]any{"at": l.at})
		wantReadThrough(t, "CountPending", p, pendingIndex, "Index Scan", "Index Only Scan", "Bitmap Index Scan")
		wantNoSeqScan(t, "CountPending", p)
	})

	t.Run("a retry still finds its approval by token", func(t *testing.T) {
		retry := l.approvedWithLiveToken(t)
		values := l.binding()
		values["token_hash"] = approvals.TokenHash(retry)
		for _, query := range []string{"LiveApproval", "FittingApprovals"} {
			p := explain(t, l.authorizer, query, values)
			wantOnlyThrough(t, query, p, primaryKey)
			wantNoSeqScan(t, query, p)
		}
	})

	t.Run("a held call finds the approval still waiting without a scan", func(t *testing.T) {
		p := explain(t, l.authorizer, "WaitingApproval", l.binding())
		wantNoSeqScan(t, "WaitingApproval", p)
	})
}

// The roles that run the queries: the registry's lists and counts, and the
// Authorizer's retry and held-call reads.
const (
	roleRegistry   = "auro_registry"
	roleAuthorizer = "auro_authorizer"
)

// largeTable is the first scenario's GIVEN: a seeded database with 200,000 more
// approvals, analysed.
type largeTable struct {
	db *dbtest.DB
	at time.Time // now, as every query's @at, and what the rows are placed around

	// Logins holding the roles that run the queries, so each EXPLAIN plans as the
	// registry or the Authorizer would.
	registry, authorizer *pgxpool.Pool

	// The seed's rows the approvals name, as ids in text.
	intake, jordan, updateCase, rule, policy, apply, group string
}

// newLargeTable loads the migrations and the Northwind seed into dbtest's
// Postgres, then adds 200,000 approvals for the seed's intake agent calling
// case-system.update-case under case-updates-need-approval, each with Jordan
// Blake, the one Finance lead, as its one approvals.approver row:
//
//   - The 200 newest are pending, requested in the last 200 minutes, each
//     expiring 24 hours after it was requested, so in the future. A pending
//     approval is a recent one, since a gate's approvals expire in a day.
//   - The rest were requested from a day ago back to a year ago, 157 seconds
//     apart, and split evenly between approved, denied and expired, 66,600 each.
//     Jordan decided the approved and denied ones ten minutes after each was
//     requested.
//
// Then ANALYZE, with no table named. That analyses approvals.approval and
// approvals.approver, as the scenario says, and the seed's other tables too, so
// when autovacuum gets to them can't change a plan from one run to the next.
func newLargeTable(t *testing.T) *largeTable {
	t.Helper()
	d := seededDB(t)
	l := &largeTable{db: d, at: time.Now().UTC().Truncate(time.Second)}
	l.intake = queryString(t, d, `SELECT id::text FROM registry.principal WHERE key = $1::text`, keyIntakeAgent)
	l.jordan = queryString(t, d, `SELECT id::text FROM registry.principal WHERE key = $1::text`, keyJordan)
	l.updateCase = queryString(t, d, `
		SELECT id::text FROM registry.resource WHERE type::text = 'tool' AND key = $1::text`, keyUpdateCase)
	l.rule = queryString(t, d, `SELECT id::text FROM registry.rule WHERE key = $1::text`, keyUpdatesGate)
	l.policy = queryString(t, d, `
		SELECT p.id::text FROM registry.policy p
		JOIN registry.policy_rule pr ON pr.policy_id = p.id
		JOIN registry.rule r ON r.id = pr.rule_id
		WHERE r.key = $1::text
		ORDER BY p.key LIMIT 1`, keyUpdatesGate)
	l.apply = queryString(t, d, `
		SELECT id::text FROM registry.apply WHERE status = 'applied' ORDER BY started_at DESC LIMIT 1`)
	l.group = queryString(t, d, `SELECT id::text FROM registry."group" WHERE key = $1::text`, keyFinanceLeads)

	tag, err := d.Pool.Exec(t.Context(), `
		WITH spread AS (
		  SELECT CASE WHEN g <= $1::int THEN 'pending'
		              ELSE (ARRAY['approved', 'denied', 'expired'])[1 + g % 3] END AS status,
		         CASE WHEN g <= $1::int THEN $2::timestamptz - g * interval '1 minute'
		              ELSE $2::timestamptz - interval '1 day' - (g - $1::int) * interval '157 seconds' END AS requested_at
		  FROM generate_series(1, $3::int) AS g
		), added AS (
		  INSERT INTO approvals.approval (id, status, requested_at, expires_at, decided_at, decided_by_id,
		    actor_id, action, resource_id, rule_id, policy_id, apply_id, context, approver_group_id,
		    created_at, updated_at)
		  SELECT gen_random_uuid(), s.status, s.requested_at, s.requested_at + interval '24 hours',
		         CASE WHEN s.status IN ('approved', 'denied') THEN s.requested_at + interval '10 minutes' END,
		         CASE WHEN s.status IN ('approved', 'denied') THEN $4::uuid END,
		         $5::uuid, 'call'::vocab.action, $6::uuid, $7::uuid, $8::uuid, $9::uuid,
		         jsonb_build_object('reason', $10::text), $11::uuid,
		         s.requested_at,
		         CASE WHEN s.status = 'pending' THEN s.requested_at ELSE s.requested_at + interval '10 minutes' END
		  FROM spread s
		  RETURNING id, requested_at
		)
		INSERT INTO approvals.approver (approval_id, principal_id, added_at)
		SELECT id, $4::uuid, requested_at FROM added`,
		largePending, l.at, largeApprovals, l.jordan,
		l.intake, l.updateCase, l.rule, l.policy, l.apply, largeReason, l.group)
	if err != nil {
		t.Fatalf("setup: add %d approvals for %s, each with %s in its pool: %v", largeApprovals, keyIntakeAgent, keyJordan, err)
	}
	if tag.RowsAffected() != largeApprovals {
		t.Fatalf("setup: added %d approvals.approver rows, want %d, one for each approval added", tag.RowsAffected(), largeApprovals)
	}
	mustExec(t, d, `ANALYZE`)
	l.registry = d.PoolAs(t, roleRegistry)
	l.authorizer = d.PoolAs(t, roleAuthorizer)
	return l
}

// pendingTab is ListApprovals' parameters as the Pending tab sends them for a
// page of 50, viewed by Jordan Blake now: statuses {pending}, and the after
// values, which a first page, with paged false, doesn't read.
func (l *largeTable) pendingTab(paged bool, afterAt time.Time, afterID string) map[string]any {
	return map[string]any{
		"statuses":  []string{"pending"},
		"paged":     paged,
		"after_at":  afterAt,
		"after_id":  afterID,
		"row_limit": int32(pageSize),
		"at":        l.at,
		"viewer_id": l.jordan,
	}
}

// binding is the Authorizer's retry and held-call parameters, now, for the seed's
// intake agent, acting for nobody, calling case-system.update-case.
func (l *largeTable) binding() map[string]any {
	return map[string]any{
		"at":              l.at,
		"actor_id":        l.intake,
		"on_behalf_of_id": nil,
		"action":          "call",
		"resource_id":     l.updateCase,
	}
}

// approvedWithLiveToken adds one approved approval for the binding, with Jordan
// Blake in its pool, and one approvals.token row as AURO-28's approve leaves it:
// token_hash TokenHash(id), issued a minute ago, expiring 15 minutes after, and
// unused. It returns the approval's id.
func (l *largeTable) approvedWithLiveToken(t *testing.T) uuid.UUID {
	t.Helper()
	ctx := t.Context()
	id := uuid.Must(uuid.NewV7())
	requested := l.at.Add(-10 * time.Minute)
	decided := l.at.Add(-time.Minute)
	err := pgx.BeginFunc(ctx, l.db.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO approvals.approval (id, status, requested_at, expires_at, decided_at, decided_by_id,
			  actor_id, action, resource_id, rule_id, policy_id, apply_id, context, approver_group_id,
			  created_at, updated_at)
			VALUES ($1::uuid, 'approved', $2::timestamptz, $2::timestamptz + interval '24 hours', $3::timestamptz, $4::uuid,
			  $5::uuid, 'call'::vocab.action, $6::uuid, $7::uuid, $8::uuid, $9::uuid,
			  jsonb_build_object('reason', $10::text), $11::uuid, $2::timestamptz, $3::timestamptz)`,
			id.String(), requested, decided, l.jordan,
			l.intake, l.updateCase, l.rule, l.policy, l.apply, largeReason, l.group); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO approvals.approver (approval_id, principal_id, added_at)
			VALUES ($1::uuid, $2::uuid, $3::timestamptz)`,
			id.String(), l.jordan, requested); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO approvals.token (id, approval_id, token_hash, issued_at, expires_at)
			VALUES ($1::uuid, $2::uuid, $3::bytea, $4::timestamptz, $4::timestamptz + interval '15 minutes')`,
			uuid.Must(uuid.NewV7()).String(), id.String(), approvals.TokenHash(id), decided)
		return err
	})
	if err != nil {
		t.Fatalf("setup: add an approved approval with a live token for %s calling %s: %v", keyIntakeAgent, keyUpdateCase, err)
	}
	// The scenario's approval is one the Authorizer's retry reads would find.
	var live bool
	if err := l.db.Pool.QueryRow(ctx, `
		SELECT EXISTS (
		  SELECT FROM approvals.token t JOIN approvals.approval a ON a.id = t.approval_id
		  WHERE a.id = $1::uuid AND a.status = 'approved' AND t.used_at IS NULL AND t.expires_at > $2::timestamptz)`,
		id.String(), l.at).Scan(&live); err != nil || !live {
		t.Fatalf("setup: approval %s isn't approved with a live token at %s (err %v)", id, l.at, err)
	}
	return id
}
