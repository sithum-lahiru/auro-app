//go:build acceptance

package approvalsservice

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// registrySchemas are the schemas in which the registry role writes every table.
var registrySchemas = []string{"registry", "approvals", "connect", "jobs", "auth", "evidence"}

// The two inserts of "the Authorizer opens an approval": the approval for the
// seed's intake agent, then its approver, Jordan Blake, each selecting the
// principal's id from registry.principal. $1 is the approval's id and $2 the
// principal's key.
const (
	authorizerInsertsApproval = `
		INSERT INTO approvals.approval (id, status, requested_at, expires_at, actor_id, action, created_at, updated_at)
		SELECT $1::uuid, 'pending'::text, now(), now() + interval '1 day', p.id, 'write'::vocab.action, now(), now()
		FROM registry.principal p WHERE p.key = $2::text`
	authorizerInsertsApprover = `
		INSERT INTO approvals.approver (approval_id, principal_id, added_at)
		SELECT $1::uuid, p.id, now()
		FROM registry.principal p WHERE p.key = $2::text`
)

// authorizerOpens runs the two inserts in tx, for the approval id.
func authorizerOpens(t *testing.T, tx pgx.Tx, id string) error {
	ctx := t.Context()
	if err := execOne(ctx, tx, authorizerInsertsApproval, id, keyIntakeAgent); err != nil {
		return fmt.Errorf("insert into approvals.approval: %w", err)
	}
	if err := execOne(ctx, tx, authorizerInsertsApprover, id, keyJordan); err != nil {
		return fmt.Errorf("insert into approvals.approver: %w", err)
	}
	return nil
}

// Requirement: Grants per role, as this change's data-model delta states it.
// AURO-67's locked copy isn't run again (ADR-008), so every scenario of the
// modified requirement is here.
func TestGrantsPerRole(t *testing.T) {
	d := newSeededDB(t)
	ids := readSeedIDs(t, d)

	// newApproval commits an approved approval of the intake agent as the owner,
	// so a token can hang off it, and returns its id.
	newApproval := func(t *testing.T) string {
		t.Helper()
		id := newID().String()
		mustExec(t, d, `
			INSERT INTO approvals.approval (id, status, requested_at, expires_at, actor_id, action, created_at, updated_at)
			VALUES ($1, 'approved', now(), now() + interval '1 day', $2, 'write', now(), now())`,
			id, ids.intakeAgent.String())
		return id
	}
	// newToken commits an unused token of the approval as the owner, and returns its id.
	newToken := func(t *testing.T, approval string) string {
		t.Helper()
		id := newID().String()
		mustExec(t, d, `
			INSERT INTO approvals.token (id, approval_id, token_hash, issued_at, expires_at)
			VALUES ($1, $2, sha256(convert_to($3::text, 'UTF8')), now(), now() + interval '15 minutes')`,
			id, approval, approval)
		return id
	}

	t.Run("the registry role", func(t *testing.T) {
		ctx := t.Context()
		tables := allStrings(t, d, `
			SELECT format('%I.%I', n.nspname, c.relname)
			FROM pg_catalog.pg_class c
			JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname::text = ANY($1) AND c.relkind IN ('r', 'p') AND NOT c.relispartition
			ORDER BY 1`, registrySchemas)
		for _, schema := range registrySchemas {
			if !slices.ContainsFunc(tables, func(table string) bool { return strings.HasPrefix(table, schema+".") }) {
				t.Errorf("found no table in %s, so the scenario can't check it", schema)
			}
		}
		for _, table := range tables {
			var all bool
			if err := d.Pool.QueryRow(ctx, `
				SELECT has_table_privilege($1::name, $2::text, 'SELECT')
				   AND has_table_privilege($1::name, $2::text, 'INSERT')
				   AND has_table_privilege($1::name, $2::text, 'UPDATE')`, roleRegistry, table).Scan(&all); err != nil {
				t.Fatalf("read the privileges of %s on %s: %v", roleRegistry, table, err)
			}
			if !all {
				t.Errorf("%s can't insert, update and select on %s", roleRegistry, table)
			}
		}

		// The statements themselves, on the four tables this change writes.
		approval, token, notification := newID().String(), newID().String(), newID().String()
		mustAsRole(t, d, roleRegistry, func(tx pgx.Tx) error {
			for _, s := range []struct {
				what string
				sql  string
				args []any
			}{
				{"insert into approvals.approval", `
					INSERT INTO approvals.approval (id, status, requested_at, expires_at, actor_id, action, created_at, updated_at)
					VALUES ($1, 'pending', now(), now() + interval '1 day', $2, 'write', now(), now())`,
					[]any{approval, ids.intakeAgent.String()}},
				{"insert into approvals.approver", `
					INSERT INTO approvals.approver (approval_id, principal_id, added_at) VALUES ($1, $2, now())`,
					[]any{approval, ids.jordan.String()}},
				{"insert into approvals.token", `
					INSERT INTO approvals.token (id, approval_id, token_hash, issued_at, expires_at)
					VALUES ($1, $2, sha256(convert_to($3::text, 'UTF8')), now(), now() + interval '15 minutes')`,
					[]any{token, approval, approval}},
				{"insert into approvals.notification", `
					INSERT INTO approvals.notification (id, approval_id, approver_id, channel, created_at)
					VALUES ($1, $2, $3, 'teams', now())`,
					[]any{notification, approval, ids.jordan.String()}},
				{"update approvals.approval", `
					UPDATE approvals.approval SET note = 'Northwind note', updated_at = now() WHERE id = $1`,
					[]any{approval}},
				{"update approvals.approver", `
					UPDATE approvals.approver SET added_at = now() WHERE approval_id = $1`,
					[]any{approval}},
				{"update approvals.token", `
					UPDATE approvals.token SET expires_at = now() + interval '5 minutes' WHERE id = $1`,
					[]any{token}},
				{"update approvals.notification", `
					UPDATE approvals.notification SET sent_at = now() WHERE id = $1`,
					[]any{notification}},
			} {
				if err := execOne(ctx, tx, s.sql, s.args...); err != nil {
					return fmt.Errorf("%s: %w", s.what, err)
				}
			}
			for _, s := range []struct{ table, column, id string }{
				{"approvals.approval", "id", approval},
				{"approvals.approver", "approval_id", approval},
				{"approvals.token", "id", token},
				{"approvals.notification", "id", notification},
			} {
				if err := wantCount(ctx, tx, 1, "SELECT count(*) FROM "+s.table+" WHERE "+s.column+" = $1", s.id); err != nil {
					return fmt.Errorf("select from %s: %w", s.table, err)
				}
			}
			if _, err := tx.Exec(ctx, `SELECT count(*) FROM decisions.decision`); err != nil {
				return fmt.Errorf("select from decisions.decision: %w", err)
			}
			return nil
		})
	})

	t.Run("only the Authorizer writes the log", func(t *testing.T) {
		// seq is a literal, so the refusal can only come from the log itself.
		deniedAs(t, d, roleRegistry, `
			INSERT INTO decisions.decision
			  (id, seq, "at", entry_point, kind, actor_id, identification, action, result, reason)
			VALUES ($1, 1, now(), 'gateway', 'decision', $2, 'signed', 'invoke', 'allow', 'northwind test decision')`,
			newID().String(), ids.intakeAgent.String())
	})

	t.Run("what the registry role may delete", func(t *testing.T) {
		for _, table := range []string{
			"registry.group_member",
			"registry.group_mapping",
			"registry.label_mapping",
			"registry.policy_rule",
			"registry.policy_scope",
			"approvals.token",
			"jobs.job",
			"auth.session",
		} {
			if err := statement(t, d, roleRegistry, "DELETE FROM "+table); err != nil {
				t.Errorf("as %s, delete from %s: %v", roleRegistry, table, err)
			}
		}
	})

	t.Run("what the registry role may not delete", func(t *testing.T) {
		for _, table := range []string{
			"registry.principal",
			"registry.rule",
			"approvals.approval",
			"connect.interaction",
			"evidence.pack",
		} {
			deniedAs(t, d, roleRegistry, "DELETE FROM "+table)
		}
	})

	t.Run("no role but the owner truncates", func(t *testing.T) {
		for _, role := range []string{roleRegistry, roleAuthorizer} {
			for _, table := range []string{"jobs.job", "auth.session", "registry.group_member"} {
				deniedAs(t, d, role, "TRUNCATE "+table)
			}
		}
	})

	t.Run("the Authorizer role reads the registry", func(t *testing.T) {
		ctx := t.Context()
		mustAsRole(t, d, roleAuthorizer, func(tx pgx.Tx) error {
			return wantCount(ctx, tx, 1, `SELECT count(*) FROM registry.rule WHERE id = $1`, ids.rule.String())
		})
		deniedAs(t, d, roleAuthorizer, `UPDATE registry.rule SET description = 'rewritten' WHERE id = $1`, ids.rule.String())
	})

	t.Run("the Authorizer role and the other schemas", func(t *testing.T) {
		for _, table := range []string{
			"connect.source",
			"jobs.job",
			"auth.session",
			"evidence.pack",
			"approvals.approver",
			"approvals.notification",
		} {
			deniedAs(t, d, roleAuthorizer, "SELECT count(*) FROM "+table)
		}
	})

	t.Run("the Authorizer consumes a token", func(t *testing.T) {
		ctx := t.Context()
		approval := newApproval(t)
		token := newToken(t, approval)
		mustAsRole(t, d, roleAuthorizer, func(tx pgx.Tx) error {
			if err := wantCount(ctx, tx, 1, `SELECT count(*) FROM approvals.approval WHERE id = $1`, approval); err != nil {
				return fmt.Errorf("select from approvals.approval: %w", err)
			}
			if err := wantCount(ctx, tx, 1, `SELECT count(*) FROM approvals.token WHERE id = $1`, token); err != nil {
				return fmt.Errorf("select from approvals.token: %w", err)
			}
			return execOne(ctx, tx, `UPDATE approvals.token SET used_at = now(), used_by_decision_id = $2 WHERE id = $1`,
				token, newID().String())
		})
	})

	t.Run("the Authorizer cannot touch other token columns", func(t *testing.T) {
		token := newToken(t, newApproval(t))
		deniedAs(t, d, roleAuthorizer, `UPDATE approvals.token SET expires_at = now() WHERE id = $1`, token)
		fresh := newApproval(t)
		deniedAs(t, d, roleAuthorizer, `
			INSERT INTO approvals.token (id, approval_id, token_hash, issued_at, expires_at)
			VALUES ($1, $2, sha256(convert_to($3::text, 'UTF8')), now(), now() + interval '15 minutes')`,
			newID().String(), fresh, fresh)
	})

	t.Run("the Authorizer opens an approval", func(t *testing.T) {
		id := newID().String()
		mustAsRole(t, d, roleAuthorizer, func(tx pgx.Tx) error { return authorizerOpens(t, tx, id) })
	})

	t.Run("the Authorizer cannot change an approval it opened", func(t *testing.T) {
		id := newID().String()
		commitAsRole(t, d, roleAuthorizer, func(tx pgx.Tx) error { return authorizerOpens(t, tx, id) })
		deniedAs(t, d, roleAuthorizer, `UPDATE approvals.approval SET status = 'approved' WHERE id = $1`, id)
		deniedAs(t, d, roleAuthorizer, `DELETE FROM approvals.approval WHERE id = $1`, id)
		deniedAs(t, d, roleAuthorizer, `DELETE FROM approvals.approver WHERE approval_id = $1`, id)
		deniedAs(t, d, roleAuthorizer, `
			INSERT INTO approvals.notification (id, approval_id, approver_id, channel, created_at)
			VALUES ($1, $2, $3, 'teams', now())`,
			newID().String(), id, ids.jordan.String())
	})

	t.Run("a later table inherits the grants", func(t *testing.T) {
		ctx := t.Context()
		table := "connect.northwind_later_" + randomHex(4)
		commitAsRole(t, d, roleMigrate, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `CREATE TABLE `+table+` (id uuid PRIMARY KEY)`)
			return err
		})
		mustAsRole(t, d, roleRegistry, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `SELECT count(*) FROM `+table)
			return err
		})
		deniedAs(t, d, roleAuthorizer, `SELECT count(*) FROM `+table)
		deniedAs(t, d, roleRegistry, `DELETE FROM `+table)
	})

	t.Run("the Authorizer writes a decision", func(t *testing.T) {
		ctx := t.Context()
		mustAsRole(t, d, roleAuthorizer, func(tx pgx.Tx) error {
			return execOne(ctx, tx, `
				INSERT INTO decisions.decision
				  (id, seq, "at", entry_point, kind, actor_id, identification, action, result, reason)
				VALUES ($1, nextval('decisions.decision_seq'), now(), 'gateway', 'decision', $2,
				        'signed', 'invoke', 'allow', 'northwind test decision')`,
				newID().String(), ids.intakeAgent.String())
		})
	})

	// Not a scenario: the requirement's own sentence, "exactly what the grants in
	// contract.sql allow, plus AURO-28's INSERT for auro_authorizer on
	// approvals.approval and approvals.approver, and nothing more", read for the
	// approvals schema, where this change grants. The scenarios each try one
	// statement; this reads every privilege there, so a wider grant fails too.
	t.Run("the approvals schema holds the contract's grants plus AURO-28's inserts", func(t *testing.T) {
		for _, g := range []struct{ table, registry, authorizer string }{
			{"approvals.approval", "SIU", "SI"},
			{"approvals.approver", "SIU", "I"},
			{"approvals.token", "SIUD", "SU"},
			{"approvals.notification", "SIU", ""},
		} {
			wantPrivileges(t, d, roleRegistry, g.table, g.registry)
			wantPrivileges(t, d, roleAuthorizer, g.table, g.authorizer)
		}
		updatable := allStrings(t, d, `
			SELECT attname::text FROM pg_attribute
			WHERE attrelid = 'approvals.token'::regclass AND attnum > 0 AND NOT attisdropped
			  AND has_column_privilege($1::name, attrelid, attnum, 'UPDATE')
			ORDER BY 1`, roleAuthorizer)
		if want := []string{"used_at", "used_by_decision_id"}; !slices.Equal(updatable, want) {
			t.Errorf("%s may update %q of approvals.token, want only %q", roleAuthorizer, updatable, want)
		}
	})
}
