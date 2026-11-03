//go:build acceptance

package datamodel

import (
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

func wantPrivileges(t *testing.T, d *dbtest.DB, role, table, want string) {
	t.Helper()
	var held string
	if err := d.Pool.QueryRow(t.Context(), privilegesSQL, role, table).Scan(&held); err != nil {
		t.Fatalf("read privileges of %s on %s: %v", role, table, err)
	}
	if held != want {
		t.Errorf("%s on %s: holds %q, contract grants %q", role, table, held, want)
	}
}

func TestGrantsPerRole(t *testing.T) {
	d := dbtest.New(t)

	t.Run("the registry role", func(t *testing.T) {
		ctx := t.Context()
		if len(everyRow) != 27 {
			t.Fatalf("want a row for all 27 tables outside the log, have %d", len(everyRow))
		}
		mustAsRole(t, d, roleRegistry, func(tx pgx.Tx) error {
			if err := insertEveryRow(ctx, tx); err != nil {
				return err
			}
			for _, row := range everyRow {
				if err := execOne(ctx, tx, row.update); err != nil {
					return fmt.Errorf("update %s: %w", row.table, err)
				}
				var rows int
				if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+row.table).Scan(&rows); err != nil {
					return fmt.Errorf("select from %s: %w", row.table, err)
				}
				if rows == 0 {
					return fmt.Errorf("select from %s saw no rows", row.table)
				}
			}
			_, err := tx.Exec(ctx, `SELECT count(*) FROM decisions.decision`)
			return err
		})
	})

	t.Run("only the Authorizer writes the log", func(t *testing.T) {
		// seq is a literal, so the refusal can only come from the log itself and not
		// from the sequence, which the registry role also lacks.
		deniedAs(t, d, roleRegistry, `
			INSERT INTO decisions.decision
			  (id, seq, "at", entry_point, kind, actor_id, identification, action, result, reason)
			VALUES ($1, 1, '2026-11-15T10:00:00Z', 'gateway', 'decision', $2,
			        'signed', 'invoke', 'allow', 'northwind test decision')`,
			newID(), newPrincipal(t, d, "declared"))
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
			t.Run(table, func(t *testing.T) {
				ctx := t.Context()
				mustAsRole(t, d, roleRegistry, func(tx pgx.Tx) error {
					if err := insertEveryRow(ctx, tx); err != nil {
						return err
					}
					tag, err := tx.Exec(ctx, "DELETE FROM "+table)
					if err != nil {
						return err
					}
					if tag.RowsAffected() == 0 {
						return fmt.Errorf("delete from %s removed nothing", table)
					}
					return nil
				})
			})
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
			t.Run(table, func(t *testing.T) {
				deniedAs(t, d, roleRegistry, "DELETE FROM "+table)
			})
		}
	})

	t.Run("no role but the owner truncates", func(t *testing.T) {
		for _, role := range []string{roleRegistry, roleAuthorizer} {
			for _, table := range []string{"jobs.job", "auth.session", "registry.group_member"} {
				t.Run(role+" "+table, func(t *testing.T) {
					deniedAs(t, d, role, "TRUNCATE "+table)
				})
			}
		}
	})

	t.Run("the Authorizer role reads the registry", func(t *testing.T) {
		ctx := t.Context()
		ruleID := newRule(t, d)
		mustAsRole(t, d, roleAuthorizer, func(tx pgx.Tx) error {
			return wantCount(ctx, tx, 1, `SELECT count(*) FROM registry.rule WHERE id = $1`, ruleID)
		})
		deniedAs(t, d, roleAuthorizer, `UPDATE registry.rule SET description = 'rewritten' WHERE id = $1`, ruleID)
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
			t.Run(table, func(t *testing.T) {
				deniedAs(t, d, roleAuthorizer, "SELECT count(*) FROM "+table)
			})
		}
	})

	t.Run("the Authorizer consumes a token", func(t *testing.T) {
		ctx := t.Context()
		approvalID := newApproval(t, d)
		tokenID := newToken(t, d, approvalID)
		mustAsRole(t, d, roleAuthorizer, func(tx pgx.Tx) error {
			if err := wantCount(ctx, tx, 1, `SELECT count(*) FROM approvals.approval WHERE id = $1`, approvalID); err != nil {
				return err
			}
			if err := wantCount(ctx, tx, 1, `SELECT count(*) FROM approvals.token WHERE id = $1`, tokenID); err != nil {
				return err
			}
			return execOne(ctx, tx, `UPDATE approvals.token SET used_at = now(), used_by_decision_id = $2 WHERE id = $1`,
				tokenID, newID())
		})
	})

	t.Run("the Authorizer cannot touch other token columns", func(t *testing.T) {
		tokenID := newToken(t, d, newApproval(t, d))
		deniedAs(t, d, roleAuthorizer, `UPDATE approvals.token SET expires_at = now() WHERE id = $1`, tokenID)
		deniedAs(t, d, roleAuthorizer, insertApprovalSQL, newID(), newPrincipal(t, d, "declared"))
	})

	t.Run("a later table inherits the grants", func(t *testing.T) {
		d := dbtest.New(t)
		ctx := t.Context()
		commitAsRole(t, d, roleMigrate, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `CREATE TABLE connect.northwind_later (id uuid PRIMARY KEY)`)
			return err
		})
		mustAsRole(t, d, roleRegistry, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `SELECT count(*) FROM connect.northwind_later`)
			return err
		})
		deniedAs(t, d, roleAuthorizer, `SELECT count(*) FROM connect.northwind_later`)
		deniedAs(t, d, roleRegistry, `DELETE FROM connect.northwind_later`)
	})

	t.Run("the Authorizer writes a decision", func(t *testing.T) {
		ctx := t.Context()
		actor := newPrincipal(t, d, "observed")
		mustAsRole(t, d, roleAuthorizer, func(tx pgx.Tx) error {
			return execOne(ctx, tx, insertDecisionSQL, newID(), "2026-11-15T10:00:00Z", actor)
		})
	})

	// Not a scenario: the requirement's own sentence, "exactly what the grants in
	// contract.sql allow and nothing more". The scenarios each try one thing; this
	// reads every grant, so a wider one fails too.
	t.Run("each role can do exactly what the contract grants", func(t *testing.T) {
		if len(contractGrants) != 28 {
			t.Fatalf("want all 28 tables of the contract, have %d", len(contractGrants))
		}
		for _, grant := range contractGrants {
			wantPrivileges(t, d, roleRegistry, grant.table, grant.registry)
			wantPrivileges(t, d, roleAuthorizer, grant.table, grant.authorizer)
		}

		// Partitions take decisions' default privileges, whoever created them.
		for _, partition := range allStrings(t, d, partitionsSQL) {
			wantPrivileges(t, d, roleRegistry, "decisions."+partition, "S")
			wantPrivileges(t, d, roleAuthorizer, "decisions."+partition, "SI")
		}

		wantStrings(t, "columns of approvals.token the Authorizer may update", allStrings(t, d, `
			SELECT attname::text FROM pg_attribute
			WHERE attrelid = 'approvals.token'::regclass AND attnum > 0 AND NOT attisdropped
			  AND has_column_privilege($1::name, attrelid, attnum, 'UPDATE')
			ORDER BY 1`, roleAuthorizer), []string{"used_at", "used_by_decision_id"})

		const usableSchemasSQL = `
			SELECT nspname::text FROM pg_namespace
			WHERE nspname::text = ANY($2::text[]) AND has_schema_privilege($1::name, oid, $3::text)
			ORDER BY 1`
		wantStrings(t, "schemas the registry role may use",
			allStrings(t, d, usableSchemasSQL, roleRegistry, eightSchemas, "USAGE"), sorted(eightSchemas))
		wantStrings(t, "schemas the Authorizer may use",
			allStrings(t, d, usableSchemasSQL, roleAuthorizer, eightSchemas, "USAGE"), authorizerSchemas)
		everySchema := append([]string{"goose", "public"}, eightSchemas...)
		for _, role := range []string{roleRegistry, roleAuthorizer} {
			wantStrings(t, role+" may create objects in",
				allStrings(t, d, usableSchemasSQL, role, everySchema, "CREATE"), nil)
		}

		for _, check := range []struct {
			role     string
			sequence bool
			function bool
		}{
			{roleRegistry, false, true},
			{roleAuthorizer, true, false},
		} {
			var sequence, function bool
			err := d.Pool.QueryRow(t.Context(), `
				SELECT has_sequence_privilege($1::name, 'decisions.decision_seq'::text, 'USAGE'),
				       has_function_privilege($1::name, 'decisions.ensure_partitions(int)'::text, 'EXECUTE')`,
				check.role).Scan(&sequence, &function)
			if err != nil {
				t.Fatalf("read privileges of %s: %v", check.role, err)
			}
			if sequence != check.sequence {
				t.Errorf("%s: usage on decisions.decision_seq is %v, want %v", check.role, sequence, check.sequence)
			}
			if function != check.function {
				t.Errorf("%s: execute on ensure_partitions is %v, want %v", check.role, function, check.function)
			}
		}
	})
}
