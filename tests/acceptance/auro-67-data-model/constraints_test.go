//go:build acceptance

package datamodel

import (
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

func TestOneCurrentApprovalPerModelOneLiveTokenPerApproval(t *testing.T) {
	d := dbtest.New(t)

	t.Run("a second current model approval", func(t *testing.T) {
		resourceID := newResource(t, d)
		mustExec(t, d, insertModelApprovalSQL, newID(), resourceID)
		err := statement(t, d, roleRegistry, insertModelApprovalSQL, newID(), resourceID)
		wantUniqueViolation(t, err, "model_approval_current")
	})

	t.Run("a second unused token", func(t *testing.T) {
		approvalID := newApproval(t, d)
		newToken(t, d, approvalID)
		err := statement(t, d, roleRegistry, insertTokenSQL, newID(), approvalID, newID())
		wantUniqueViolation(t, err, "token_live")
	})

	t.Run("a used token is frozen", func(t *testing.T) {
		tokenID := newToken(t, d, newApproval(t, d))
		useToken(t, d, tokenID)
		before := rowJSON(t, d, "approvals.token", tokenID)
		for _, role := range []string{roleAuthorizer, roleRegistry} {
			t.Run(role, func(t *testing.T) {
				err := statement(t, d, role, `UPDATE approvals.token SET used_at = NULL WHERE id = $1`, tokenID)
				wantCode(t, err, codeRestrictViolation)
				wantRowUnchanged(t, d, "approvals.token", tokenID, before)
			})
		}
	})

	t.Run("a token after the first is used", func(t *testing.T) {
		ctx := t.Context()
		approvalID := newApproval(t, d)
		useToken(t, d, newToken(t, d, approvalID))
		mustAsRole(t, d, roleRegistry, func(tx pgx.Tx) error {
			return execOne(ctx, tx, insertTokenSQL, newID(), approvalID, newID())
		})
	})
}

func TestCleanupCanDeleteAJob(t *testing.T) {
	d := dbtest.New(t)

	t.Run("a job a sync run and a pack point at", func(t *testing.T) {
		ctx := t.Context()
		jobID, sourceID, runID, packID := newID(), newID(), newID(), newID()
		mustAsRole(t, d, roleRegistry, func(tx pgx.Tx) error {
			if err := execOne(ctx, tx, `
				INSERT INTO jobs.job (id, kind, status, created_at)
				VALUES ($1, 'connect.sync', 'succeeded', now())`, jobID); err != nil {
				return err
			}
			if err := execOne(ctx, tx, `
				INSERT INTO connect.source (id, vendor, kind, account_ref, created_at, updated_at)
				VALUES ($1, 'example-vendor', 'audit', 'northwind', now(), now())`, sourceID); err != nil {
				return err
			}
			if err := execOne(ctx, tx, `
				INSERT INTO connect.sync_run (id, source_id, job_id, started_at, status)
				VALUES ($1, $2, $3, now(), 'succeeded')`, runID, sourceID, jobID); err != nil {
				return err
			}
			if err := execOne(ctx, tx, `
				INSERT INTO evidence.pack (id, pack_key, period_start, period_end, job_id, status, created_at)
				VALUES ($1, 'privacy-act', '2026-10-01', '2026-10-31', $2, 'ready', now())`, packID, jobID); err != nil {
				return err
			}

			if err := execOne(ctx, tx, `DELETE FROM jobs.job WHERE id = $1`, jobID); err != nil {
				return err
			}

			if err := wantCount(ctx, tx, 1, `SELECT count(*) FROM connect.sync_run WHERE id = $1 AND job_id IS NULL`, runID); err != nil {
				return err
			}
			return wantCount(ctx, tx, 1, `SELECT count(*) FROM evidence.pack WHERE id = $1 AND job_id IS NULL`, packID)
		})
	})
}

func TestGroupMembershipIsHeldPerSource(t *testing.T) {
	d := dbtest.New(t)

	const membersSQL = `
		SELECT source::text || ' ' || issuer FROM registry.group_member
		WHERE group_id = $1 AND principal_id = $2
		ORDER BY 1`

	t.Run("declared and observed in one group", func(t *testing.T) {
		ctx := t.Context()
		group, principal := newGroup(t, d), newPrincipal(t, d, "declared")
		mustAsRole(t, d, roleRegistry, func(tx pgx.Tx) error {
			if err := execOne(ctx, tx, insertMemberSQL, group, principal, "declared", ""); err != nil {
				return err
			}
			if err := execOne(ctx, tx, insertMemberSQL, group, principal, "observed", northwindIssuer); err != nil {
				return err
			}
			got, err := selectStrings(ctx, tx, membersSQL, group, principal)
			if err != nil {
				return err
			}
			return sameStrings("members", got, []string{"declared ", "observed " + northwindIssuer})
		})
	})

	t.Run("replacing observed rows leaves declared ones", func(t *testing.T) {
		ctx := t.Context()
		const otherIssuer = "https://login.northwind.test"
		group, principal := newGroup(t, d), newPrincipal(t, d, "declared")
		mustAsRole(t, d, roleRegistry, func(tx pgx.Tx) error {
			if err := execOne(ctx, tx, insertMemberSQL, group, principal, "declared", ""); err != nil {
				return err
			}
			if err := execOne(ctx, tx, insertMemberSQL, group, principal, "observed", northwindIssuer); err != nil {
				return err
			}
			if err := execOne(ctx, tx, insertMemberSQL, group, principal, "observed", otherIssuer); err != nil {
				return err
			}

			if err := execOne(ctx, tx, `
				DELETE FROM registry.group_member
				WHERE principal_id = $1 AND source = 'observed' AND issuer = $2`, principal, northwindIssuer); err != nil {
				return err
			}

			got, err := selectStrings(ctx, tx, membersSQL, group, principal)
			if err != nil {
				return err
			}
			return sameStrings("members", got, []string{"declared ", "observed " + otherIssuer})
		})
	})
}

func TestIdentitiesAndInteractionsAreUniqueOnTheirNaturalKeys(t *testing.T) {
	d := dbtest.New(t)

	t.Run("one identity per issuer and subject", func(t *testing.T) {
		ctx := t.Context()
		first, second := newPrincipal(t, d, "declared"), newPrincipal(t, d, "declared")
		subject := newID()
		err := d.AsRole(t, roleRegistry, func(tx pgx.Tx) error {
			if err := execOne(ctx, tx, insertIdentitySQL, newID(), first, northwindIssuer, subject, "declared"); err != nil {
				return err
			}
			return execOne(ctx, tx, insertIdentitySQL, newID(), second, northwindIssuer, subject, "declared")
		})
		wantUniqueViolation(t, err, "principal_identity_issuer_subject_key")
	})

	t.Run("an interaction read twice", func(t *testing.T) {
		ctx := t.Context()
		const upsert = `
			INSERT INTO connect.interaction
			  (id, vendor, account_ref, thread_ref, message_ref, status, first_seen_at, updated_at)
			VALUES ($1, 'example-vendor', 'northwind', 'thread-1', 'message-1', 'provisional', now(), now())
			ON CONFLICT (vendor, account_ref, thread_ref, message_ref) DO UPDATE SET updated_at = EXCLUDED.updated_at
			RETURNING id::text`
		mustAsRole(t, d, roleRegistry, func(tx pgx.Tx) error {
			var first, second string
			if err := tx.QueryRow(ctx, upsert, newID()).Scan(&first); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, upsert, newID()).Scan(&second); err != nil {
				return err
			}
			if first != second {
				return fmt.Errorf("two reads returned two ids: %s and %s", first, second)
			}
			return wantCount(ctx, tx, 1, `
				SELECT count(*) FROM connect.interaction
				WHERE vendor = 'example-vendor' AND account_ref = 'northwind'
				  AND thread_ref = 'thread-1' AND message_ref = 'message-1'`)
		})
	})
}

func TestConventionsHoldAcrossEveryTable(t *testing.T) {
	d := dbtest.New(t)

	t.Run("time columns", func(t *testing.T) {
		const columnsOfTypeSQL = `
			SELECT c.table_schema::text || '.' || c.table_name::text || '.' || c.column_name::text
			FROM information_schema.columns c
			WHERE c.table_schema::text = ANY($1::text[]) AND c.data_type::text = $2`
		wantStrings(t, "columns without a time zone",
			allStrings(t, d, columnsOfTypeSQL, eightSchemas, "timestamp without time zone"), nil)
		if len(allStrings(t, d, columnsOfTypeSQL, eightSchemas, "timestamp with time zone")) == 0 {
			t.Fatal("read no time columns at all, so the check above proves nothing")
		}
	})

	t.Run("lifecycle statuses are checked text", func(t *testing.T) {
		err := statement(t, d, roleRegistry, `
			INSERT INTO registry.rule (id, key, origin, content_hash, status, created_at, updated_at)
			VALUES ($1, 'rule:northwind-draft', 'custom', 'sha256:northwind', 'draft', now(), now())`, newID())
		wantCode(t, err, codeCheckViolation)

		// The requirement says every lifecycle status, and the scenario tries one.
		wantStrings(t, "status columns that are not checked text", allStrings(t, d, `
			SELECT c.table_schema::text || '.' || c.table_name::text
			FROM information_schema.columns c
			WHERE c.table_schema::text = ANY($1::text[])
			  AND c.column_name::text = 'status'
			  AND (
			    c.data_type::text <> 'text'
			    OR NOT EXISTS (
			      SELECT 1
			      FROM pg_constraint k
			      JOIN pg_class r ON r.oid = k.conrelid
			      JOIN pg_namespace n ON n.oid = r.relnamespace
			      JOIN pg_attribute a ON a.attrelid = k.conrelid AND a.attnum = ANY(k.conkey)
			      WHERE k.contype = 'c'
			        AND n.nspname::text = c.table_schema::text
			        AND r.relname::text = c.table_name::text
			        AND a.attname::text = 'status'
			    )
			  )`, eightSchemas), nil)
	})

	t.Run("declared rows carry a key, observed rows need none", func(t *testing.T) {
		ctx := t.Context()
		wantCode(t, statement(t, d, roleRegistry, insertPrincipalSQL, newID(), nil, "declared"), codeCheckViolation)
		mustAsRole(t, d, roleRegistry, func(tx pgx.Tx) error {
			return execOne(ctx, tx, insertPrincipalSQL, newID(), nil, "observed")
		})

		// The requirement names resources too.
		wantCode(t, statement(t, d, roleRegistry, insertResourceSQL, newID(), nil, "declared"), codeCheckViolation)
		mustAsRole(t, d, roleRegistry, func(tx pgx.Tx) error {
			return execOne(ctx, tx, insertResourceSQL, newID(), nil, "observed")
		})
	})
}
