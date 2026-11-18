//go:build acceptance

package authorizerapprovals

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/approvals"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

// The tests arrange and read state with plain SQL through dbtest's Pool, the
// container's superuser, except where a fixture is inserted as the role that
// would write it. Every name is qualified, and every id is passed and read as
// text. The tables and columns are AURO-67's contract.sql.

const (
	roleAuthorizer = "auro_authorizer"
	roleRegistry   = "auro_registry"
)

// fixtureReason is the reason an approval inserted here keeps for its card.
const fixtureReason = "Updating a case needs a Finance lead's approval."

func mustExec(t *testing.T, d *dbtest.DB, sql string, args ...any) {
	t.Helper()
	if _, err := d.Pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("setup failed: %v\n%s", err, sql)
	}
}

func queryString(t *testing.T, d *dbtest.DB, sql string, args ...any) string {
	t.Helper()
	var s string
	if err := d.Pool.QueryRow(t.Context(), sql, args...).Scan(&s); err != nil {
		t.Fatalf("query failed: %v\n%s %v", err, sql, args)
	}
	return s
}

// queryID is a query's one id, read as text.
func queryID(t *testing.T, d *dbtest.DB, sql string, args ...any) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(queryString(t, d, sql, args...))
	if err != nil {
		t.Fatalf("not an id: %v\n%s %v", err, sql, args)
	}
	return id
}

func allStrings(t *testing.T, d *dbtest.DB, sql string, args ...any) []string {
	t.Helper()
	rows, err := d.Pool.Query(t.Context(), sql, args...)
	if err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	values, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return values
}

func countRows(t *testing.T, d *dbtest.DB, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := d.Pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return n
}

// jsonRows runs a query that selects one column, to_jsonb(row)::text, and
// decodes each row it returns, so a uuid, an enum, an array and a jsonb column
// each compare as what they print, and a null is nil.
func jsonRows(t *testing.T, d *dbtest.DB, sql string, args ...any) []map[string]any {
	t.Helper()
	var rows []map[string]any
	for _, text := range allStrings(t, d, sql, args...) {
		var row map[string]any
		if err := json.Unmarshal([]byte(text), &row); err != nil {
			t.Fatalf("a row is not a JSON object: %v\n%s", err, text)
		}
		rows = append(rows, row)
	}
	return rows
}

// commitAsRole runs fn as role and keeps its work.
func commitAsRole(t *testing.T, d *dbtest.DB, role string, fn func(tx pgx.Tx) error) {
	t.Helper()
	ctx := t.Context()
	err := pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+role); err != nil {
			return err
		}
		return fn(tx)
	})
	if err != nil {
		t.Fatalf("as %s, committed: %v", role, err)
	}
}

// setSeedIssuer makes the Northwind seed put its oidc identities under issuer.
func setSeedIssuer(t *testing.T, d *dbtest.DB, issuer string) {
	t.Helper()
	name := queryString(t, d, `SELECT current_database()::text`)
	mustExec(t, d, `ALTER DATABASE `+pgx.Identifier{name}.Sanitize()+` SET auro.seed_issuer = `+sqlLiteral(issuer))
}

func sqlLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// addCaseTools adds the case system's two tools as AURO-107's seed declares
// them, unless the seed already has them (design.md, "The tool's rows"):
// resources of type tool under the system case-system, keyed in the seed's
// kebab case, and their registry.tool rows with the connector's own names.
func addCaseTools(t *testing.T, d *dbtest.DB) {
	t.Helper()
	for _, tool := range []struct{ key, name, display string }{
		{keyUpdateCase, toolUpdateCase, "Update a case"},
		{keySearchCases, toolSearchCases, "Search cases"},
	} {
		mustExec(t, d, `
			INSERT INTO registry.resource (id, type, key, display_name, source, status, system_id, created_at, updated_at)
			SELECT $1::uuid, 'tool', $2::text, $3::text, 'seeded', 'active', s.id, now(), now()
			FROM registry.resource s
			WHERE s.type = 'system' AND s.key = $4::text
			ON CONFLICT DO NOTHING`,
			newID().String(), tool.key, tool.display, keyCaseSystem)
		mustExec(t, d, `
			INSERT INTO registry.tool (resource_id, connector, tool_name)
			SELECT r.id, $2::text, $3::text FROM registry.resource r WHERE r.key = $1::text
			ON CONFLICT DO NOTHING`,
			tool.key, toolConnector, tool.name)
	}
}

// addUpdatesGate adds AURO-107's gate, case-updates-need-approval, unless the
// registry already holds it: a call that needs approval, in the pack that holds
// case-writes-need-approval, as the pack's comment "one approval never lifts
// both" has the two side by side. The fake rules name it, and the writer
// records only rules the registry holds.
func addUpdatesGate(t *testing.T, d *dbtest.DB) {
	t.Helper()
	mustExec(t, d, `
		INSERT INTO registry.rule (id, key, origin, action, effect, description, content_hash, status,
		  last_apply_id, created_at, updated_at)
		SELECT $1::uuid, $2::text, w.origin, 'call', 'require_approval', $3::text, $4::text, 'active',
		  w.last_apply_id, now(), now()
		FROM registry.rule w
		WHERE w.key = $5::text
		ON CONFLICT DO NOTHING`,
		newID().String(), keyUpdatesGate, fixtureReason, "acceptance-"+randomHex(16), keyWritesGate)
	mustExec(t, d, `
		INSERT INTO registry.policy_rule (policy_id, rule_id)
		SELECT pr.policy_id, u.id
		FROM registry.rule u, registry.rule w
		JOIN registry.policy_rule pr ON pr.rule_id = w.id
		WHERE u.key = $1::text AND w.key = $2::text
		  AND NOT EXISTS (SELECT FROM registry.policy_rule x WHERE x.rule_id = u.id)
		ON CONFLICT DO NOTHING`,
		keyUpdatesGate, keyWritesGate)
}

// packOf is the id and key of the pack that holds the rule keyed rule.
func packOf(t *testing.T, d *dbtest.DB, rule string) (uuid.UUID, string) {
	t.Helper()
	var id, key string
	err := d.Pool.QueryRow(t.Context(), `
		SELECT p.id::text, p.key FROM registry.policy p
		JOIN registry.policy_rule pr ON pr.policy_id = p.id
		JOIN registry.rule r ON r.id = pr.rule_id
		WHERE r.key = $1::text
		ORDER BY p.key LIMIT 1`, rule).Scan(&id, &key)
	if err != nil {
		t.Fatalf("find the pack that holds %s: %v", rule, err)
	}
	parsed, err := uuid.Parse(id)
	if err != nil {
		t.Fatalf("the pack that holds %s has an id that isn't a UUID: %v", rule, err)
	}
	return parsed, key
}

// identityOf is the one identity the seed gives the principal keyed key under
// seedIssuer.
func identityOf(t *testing.T, d *dbtest.DB, key string) identity {
	t.Helper()
	rows, err := d.Pool.Query(t.Context(), `
		SELECT i.issuer, i.subject FROM registry.principal_identity i
		JOIN registry.principal p ON p.id = i.principal_id
		WHERE p.key = $1::text AND i.issuer = $2::text`, key, seedIssuer)
	if err != nil {
		t.Fatalf("read %s's identities: %v", key, err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (identity, error) {
		var i identity
		err := row.Scan(&i.issuer, &i.subject)
		return i, err
	})
	if err != nil {
		t.Fatalf("read %s's identities: %v", key, err)
	}
	if len(found) != 1 {
		t.Fatalf("the seed gives %s %d identities under %s, want 1", key, len(found), seedIssuer)
	}
	return found[0]
}

// approvalFixture is one approvals.approval row, its pool, and maybe its token,
// as the registry leaves them.
type approvalFixture struct {
	id          uuid.UUID
	status      string
	b           binding
	requestedAt time.Time
	expiresAt   time.Time
	decidedAt   *time.Time // when Jordan Blake decided it, or nil
	token       bool       // one live token, issued at T for the retry window
}

// insertApproval inserts a as auro_registry. Its rule and pack are AURO-107's
// gate's, its apply the seed's, and its pool Jordan Blake. Its token, when it
// has one, holds TokenHash of its id, as AURO-28's approve leaves it.
func (e *env) insertApproval(t *testing.T, a approvalFixture) {
	t.Helper()
	var person, decidedAt, decidedBy any
	if a.b.person != nil {
		person = a.b.person.String()
	}
	updatedAt := a.requestedAt
	if a.decidedAt != nil {
		decidedAt = *a.decidedAt
		decidedBy = e.ids.jordan.String()
		updatedAt = *a.decidedAt
	}
	ctx := t.Context()
	commitAsRole(t, e.db, roleRegistry, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO approvals.approval (id, status, requested_at, expires_at, decided_at, decided_by_id,
			  actor_id, on_behalf_of_id, action, resource_id, rule_id, policy_id, apply_id, context,
			  pending_decision_id, created_at, updated_at)
			VALUES ($1::uuid, $2::text, $3::timestamptz, $4::timestamptz, $5::timestamptz, $6::uuid,
			  $7::uuid, $8::uuid, $9::text::vocab.action, $10::uuid, $11::uuid, $12::uuid, $13::uuid,
			  jsonb_build_object('reason', $14::text), $15::uuid, $3::timestamptz, $16::timestamptz)`,
			a.id.String(), a.status, a.requestedAt, a.expiresAt, decidedAt, decidedBy,
			a.b.actor.String(), person, string(a.b.action), a.b.resource.String(),
			e.ids.updatesRule.String(), e.ids.updatesPolicy.String(), e.ids.apply.String(),
			fixtureReason, newID().String(), updatedAt); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO approvals.approver (approval_id, principal_id, added_at)
			VALUES ($1::uuid, $2::uuid, $3::timestamptz)`,
			a.id.String(), e.ids.jordan.String(), a.requestedAt); err != nil {
			return err
		}
		if !a.token {
			return nil
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO approvals.token (id, approval_id, token_hash, issued_at, expires_at)
			VALUES ($1::uuid, $2::uuid, $3::bytea, $4::timestamptz, $5::timestamptz)`,
			newID().String(), a.id.String(), approvals.TokenHash(a.id), e.at, e.at.Add(retryWindow))
		return err
	})
}

// approvedAs inserts design.md's approved approval for b, with id: requested
// ten minutes before T, approved by Jordan Blake at T, and one token row whose
// token_hash is TokenHash(id), expiring 15 minutes after T, unused.
func (e *env) approvedAs(t *testing.T, id uuid.UUID, b binding) uuid.UUID {
	t.Helper()
	requested := e.at.Add(-10 * time.Minute)
	decided := e.at
	e.insertApproval(t, approvalFixture{
		id:          id,
		status:      "approved",
		b:           b,
		requestedAt: requested,
		expiresAt:   requested.Add(gateExpires),
		decidedAt:   &decided,
		token:       true,
	})
	return id
}

// approved is approvedAs with a new id.
func (e *env) approved(t *testing.T, b binding) uuid.UUID {
	t.Helper()
	return e.approvedAs(t, newID(), b)
}

// waiting inserts a pending approval for b, with no token, that expires at
// expiresAt and was requested 24 hours before.
func (e *env) waiting(t *testing.T, b binding, expiresAt time.Time) uuid.UUID {
	t.Helper()
	id := newID()
	e.insertApproval(t, approvalFixture{
		id:          id,
		status:      "pending",
		b:           b,
		requestedAt: expiresAt.Add(-gateExpires),
		expiresAt:   expiresAt,
	})
	return id
}

// setStatus changes an approval's status, as the owner.
func (e *env) setStatus(t *testing.T, approval uuid.UUID, status string) {
	t.Helper()
	mustExec(t, e.db, `UPDATE approvals.approval SET status = $2::text, updated_at = $3::timestamptz WHERE id = $1::uuid`,
		approval.String(), status, e.at)
}

// setTokenExpiry changes when an approval's token expires, as the owner.
func (e *env) setTokenExpiry(t *testing.T, approval uuid.UUID, at time.Time) {
	t.Helper()
	mustExec(t, e.db, `UPDATE approvals.token SET expires_at = $2::timestamptz WHERE approval_id = $1::uuid`,
		approval.String(), at)
}

// approvalRow is what the scenarios read back from approvals.approval. A null
// id is "".
type approvalRow struct {
	status                          string
	expiresAt                       time.Time
	pendingDecision                 string
	actor, person, action, resource string
}

// approvalRow reads the approval whose id is id, and reports false when there's
// no such row.
func (e *env) approvalRow(t *testing.T, id uuid.UUID) (approvalRow, bool) {
	t.Helper()
	rows, err := e.db.Pool.Query(t.Context(), `
		SELECT status, expires_at, coalesce(pending_decision_id::text, ''), actor_id::text,
		       coalesce(on_behalf_of_id::text, ''), action::text, coalesce(resource_id::text, '')
		FROM approvals.approval WHERE id = $1::uuid`, id.String())
	if err != nil {
		t.Fatalf("read approval %s: %v", id, err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (approvalRow, error) {
		var a approvalRow
		err := row.Scan(&a.status, &a.expiresAt, &a.pendingDecision, &a.actor, &a.person, &a.action, &a.resource)
		return a, err
	})
	if err != nil {
		t.Fatalf("read approval %s: %v", id, err)
	}
	if len(found) != 1 {
		return approvalRow{}, false
	}
	return found[0], true
}

// approversOf is an approval's pool, as principal ids, sorted.
func (e *env) approversOf(t *testing.T, approval uuid.UUID) []string {
	t.Helper()
	return allStrings(t, e.db, `
		SELECT principal_id::text FROM approvals.approver WHERE approval_id = $1::uuid ORDER BY 1`,
		approval.String())
}

// tokenState is an approval's token, as a retry leaves it.
type tokenState struct {
	usedAt *time.Time
	usedBy string // used_by_decision_id, or "" when null
}

// tokenOf is the one token row of an approval that was given one.
func (e *env) tokenOf(t *testing.T, approval uuid.UUID) tokenState {
	t.Helper()
	rows, err := e.db.Pool.Query(t.Context(), `
		SELECT used_at, coalesce(used_by_decision_id::text, '') FROM approvals.token WHERE approval_id = $1::uuid`,
		approval.String())
	if err != nil {
		t.Fatalf("read approval %s's token: %v", approval, err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (tokenState, error) {
		var s tokenState
		err := row.Scan(&s.usedAt, &s.usedBy)
		return s, err
	})
	if err != nil {
		t.Fatalf("read approval %s's token: %v", approval, err)
	}
	if len(found) != 1 {
		t.Fatalf("approval %s has %d token rows, want the one it was given", approval, len(found))
	}
	return found[0]
}

// wantUnused wants an approval's token unused.
func (e *env) wantUnused(t *testing.T, what string, approval uuid.UUID) {
	t.Helper()
	if s := e.tokenOf(t, approval); s.usedAt != nil || s.usedBy != "" {
		t.Errorf("%s: approval %s's token was used, at %v by decision %q, want it unused", what, approval, s.usedAt, s.usedBy)
	}
}

// wantUsedBy wants an approval's token used by decision, and returns it.
func (e *env) wantUsedBy(t *testing.T, what string, approval, decision uuid.UUID) tokenState {
	t.Helper()
	s := e.tokenOf(t, approval)
	if s.usedAt == nil {
		t.Errorf("%s: approval %s's token has no used_at, want it used by the allow row %s", what, approval, decision)
	}
	if !strings.EqualFold(s.usedBy, decision.String()) {
		t.Errorf("%s: approval %s's token has used_by_decision_id %q, want the allow row's id, %s", what, approval, s.usedBy, decision)
	}
	return s
}

// approvalIDs are every approval's id.
func (e *env) approvalIDs(t *testing.T) []string {
	t.Helper()
	return allStrings(t, e.db, `SELECT id::text FROM approvals.approval`)
}

func (e *env) approvalCount(t *testing.T) int {
	t.Helper()
	return countRows(t, e.db, `SELECT count(*) FROM approvals.approval`)
}

func (e *env) decisionCount(t *testing.T) int {
	t.Helper()
	return countRows(t, e.db, `SELECT count(*) FROM decisions.decision`)
}

// bindingCount is how many approvals bind b, whatever their status.
func (e *env) bindingCount(t *testing.T, b binding) int {
	t.Helper()
	var person any
	if b.person != nil {
		person = b.person.String()
	}
	return countRows(t, e.db, `
		SELECT count(*) FROM approvals.approval
		WHERE actor_id = $1::uuid AND on_behalf_of_id IS NOT DISTINCT FROM $2::uuid
		  AND action = $3::text::vocab.action AND resource_id = $4::uuid`,
		b.actor.String(), person, string(b.action), b.resource.String())
}
