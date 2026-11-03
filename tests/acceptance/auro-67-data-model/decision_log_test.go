//go:build acceptance

package datamodel

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

const (
	rewriteDecisionSQL = `UPDATE decisions.decision SET reason = 'rewritten' WHERE id = $1`
	deleteDecisionSQL  = `DELETE FROM decisions.decision WHERE id = $1`
)

// Scenarios that change the set of partitions for good take their own database, so
// each can say what the months around it hold.
func TestDecisionLogIsAppendOnlyAndPartitioned(t *testing.T) {
	d := dbtest.New(t)
	actor := newPrincipal(t, d, "declared")

	t.Run("no rewrites", func(t *testing.T) {
		id := newDecision(t, d, "2026-11-15T10:00:00Z", actor)
		before := rowJSON(t, d, "decisions.decision", id)
		for _, role := range []string{roleRegistry, roleAuthorizer} {
			t.Run(role+" update", func(t *testing.T) {
				deniedAs(t, d, role, rewriteDecisionSQL, id)
				wantRowUnchanged(t, d, "decisions.decision", id, before)
			})
			t.Run(role+" delete", func(t *testing.T) {
				deniedAs(t, d, role, deleteDecisionSQL, id)
				wantRowUnchanged(t, d, "decisions.decision", id, before)
			})
		}
	})

	t.Run("the trigger stops the owner", func(t *testing.T) {
		id := newDecision(t, d, "2026-11-15T10:00:00Z", actor)
		before := rowJSON(t, d, "decisions.decision", id)
		wantCode(t, statement(t, d, roleMigrate, rewriteDecisionSQL, id), codeRestrictViolation)
		wantRowUnchanged(t, d, "decisions.decision", id, before)
		wantCode(t, statement(t, d, roleMigrate, deleteDecisionSQL, id), codeRestrictViolation)
		wantRowUnchanged(t, d, "decisions.decision", id, before)
		wantCode(t, statement(t, d, roleMigrate, `TRUNCATE decisions.decision`), codeRestrictViolation)
		wantRowUnchanged(t, d, "decisions.decision", id, before)
	})

	t.Run("the trigger holds on a partition", func(t *testing.T) {
		id := newDecision(t, d, "2026-11-15T10:00:00Z", actor)
		err := statement(t, d, roleMigrate, `UPDATE decisions.decision_2026_11 SET reason = 'rewritten' WHERE id = $1`, id)
		wantCode(t, err, codeRestrictViolation)
	})

	t.Run("rows land in their month", func(t *testing.T) {
		november := newDecision(t, d, "2026-11-15T10:00:00Z", actor)
		january := newDecision(t, d, "2027-01-02T00:00:00Z", actor)
		wantInPartition(t, d, "decision_2026_11", november)
		wantInPartition(t, d, "decision_2027_01", january)
	})

	t.Run("a month with no partition", func(t *testing.T) {
		id := newDecision(t, d, "2099-06-01T00:00:00Z", actor)
		wantInPartition(t, d, "decision_default", id)
	})

	t.Run("one order across partitions", func(t *testing.T) {
		ctx := t.Context()
		var seqs []int64
		mustAsRole(t, d, roleAuthorizer, func(tx pgx.Tx) error {
			for _, at := range []string{"2027-01-05T00:00:00Z", "2026-11-05T00:00:00Z", "2026-12-05T00:00:00Z"} {
				var seq int64
				if err := tx.QueryRow(ctx, insertDecisionSQL+" RETURNING seq", newID(), at, actor).Scan(&seq); err != nil {
					return err
				}
				seqs = append(seqs, seq)
			}
			return nil
		})
		if len(seqs) != 3 || seqs[0] >= seqs[1] || seqs[1] >= seqs[2] {
			t.Fatalf("want seq to increase in insertion order, got %v", seqs)
		}
	})

	t.Run("a partition can be dropped", func(t *testing.T) {
		ctx := t.Context()
		dropped := newDecision(t, d, "2026-11-20T10:00:00Z", actor)
		kept := newDecision(t, d, "2026-12-20T10:00:00Z", actor)
		before := rowJSON(t, d, "decisions.decision", kept)
		mustAsRole(t, d, roleMigrate, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `DROP TABLE decisions.decision_2026_11`); err != nil {
				return err
			}
			if err := wantCount(ctx, tx, 0, `SELECT count(*) FROM decisions.decision WHERE id = $1`, dropped); err != nil {
				return err
			}
			var after string
			err := tx.QueryRow(ctx, `SELECT to_jsonb(r)::text FROM decisions.decision r WHERE r.id = $1`, kept).Scan(&after)
			if err != nil {
				return err
			}
			if after != before {
				return fmt.Errorf("a row in another partition changed:\nbefore %s\n after %s", before, after)
			}
			return nil
		})
	})

	t.Run("the registry role adds partitions through the function", func(t *testing.T) {
		d := dbtest.New(t)
		ctx := t.Context()

		// The migrations already made these four months, so the last goes first:
		// otherwise the role would only ever be shown what exists.
		last := monthFromNow(3)
		commitAsRole(t, d, roleMigrate, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "DROP TABLE decisions."+partitionOf(last))
			return err
		})

		mustAsRole(t, d, roleRegistry, func(tx pgx.Tx) error {
			first, err := ensurePartitions(ctx, tx, 3)
			if err != nil {
				return err
			}
			if got := first[monthKey(last)]; got != "created" {
				return fmt.Errorf("the missing month came back as %q, want created", got)
			}
			before, err := partitionNames(ctx, tx)
			if err != nil {
				return err
			}
			for n := range 4 {
				if name := partitionOf(monthFromNow(n)); !slices.Contains(before, name) {
					return fmt.Errorf("no partition %s in %v", name, before)
				}
			}

			again, err := ensurePartitions(ctx, tx, 3)
			if err != nil {
				return err
			}
			if len(again) != 4 {
				return fmt.Errorf("want four months from the second call, got %v", again)
			}
			for n := range 4 {
				if got := again[monthKey(monthFromNow(n))]; got != "exists" {
					return fmt.Errorf("month +%d came back as %q on the second call, want exists", n, got)
				}
			}
			after, err := partitionNames(ctx, tx)
			if err != nil {
				return err
			}
			if !slices.Equal(before, after) {
				return fmt.Errorf("the second call changed the partitions:\nbefore %v\n after %v", before, after)
			}
			return nil
		})
	})

	t.Run("migrating starts with the current month", func(t *testing.T) {
		partitions := allStrings(t, d, partitionsSQL)
		for n := range 4 {
			if name := partitionOf(monthFromNow(n)); !slices.Contains(partitions, name) {
				t.Errorf("no partition %s in %v", name, partitions)
			}
		}
		for _, name := range []string{"decision_2026_11", "decision_2026_12", "decision_2027_01", "decision_default"} {
			if !slices.Contains(partitions, name) {
				t.Errorf("no partition %s in %v", name, partitions)
			}
		}
	})

	t.Run("a month with rows in the default partition", func(t *testing.T) {
		d := dbtest.New(t)
		ctx := t.Context()
		blocked := monthFromNow(5)
		id := newDecision(t, d, midMonth(blocked), newPrincipal(t, d, "declared"))
		wantInPartition(t, d, "decision_default", id)
		before := rowJSON(t, d, "decisions.decision", id)

		var states map[string]string
		mustAsRole(t, d, roleRegistry, func(tx pgx.Tx) error {
			var err error
			states, err = ensurePartitions(ctx, tx, 6)
			return err
		})

		if got := states[monthKey(blocked)]; got != "blocked" {
			t.Errorf("the month with rows in the default came back as %q, want blocked", got)
		}
		for _, n := range []int{4, 6} {
			if got := states[monthKey(monthFromNow(n))]; got != "created" && got != "exists" {
				t.Errorf("month +%d came back as %q, want created or exists", n, got)
			}
		}
		wantRowUnchanged(t, d, "decisions.decision", id, before)
		wantInPartition(t, d, "decision_default", id)
	})

	t.Run("a table holding a month's name", func(t *testing.T) {
		d := dbtest.New(t)
		ctx := t.Context()
		next := monthFromNow(1)
		commitAsRole(t, d, roleMigrate, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "ALTER TABLE decisions.decision DETACH PARTITION decisions."+partitionOf(next))
			return err
		})

		var states map[string]string
		mustAsRole(t, d, roleRegistry, func(tx pgx.Tx) error {
			var err error
			states, err = ensurePartitions(ctx, tx, 3)
			return err
		})

		if got := states[monthKey(next)]; got != "blocked" {
			t.Fatalf("the detached month came back as %q, want blocked", got)
		}
	})

	t.Run("a partition added by the function behaves like the others", func(t *testing.T) {
		d := dbtest.New(t)
		ctx := t.Context()
		added := monthFromNow(4)
		partition := partitionOf(added)
		commitAsRole(t, d, roleRegistry, func(tx pgx.Tx) error {
			states, err := ensurePartitions(ctx, tx, 4)
			if err != nil {
				return err
			}
			if got := states[monthKey(added)]; got != "created" {
				return fmt.Errorf("month +4 came back as %q, want created", got)
			}
			return nil
		})

		actor := newPrincipal(t, d, "declared")
		id := newDecision(t, d, midMonth(added), actor)
		wantInPartition(t, d, partition, id)
		before := rowJSON(t, d, "decisions.decision", id)

		wantCode(t, statement(t, d, roleMigrate, rewriteDecisionSQL, id), codeRestrictViolation)
		err := statement(t, d, roleMigrate, "UPDATE decisions."+partition+" SET reason = 'rewritten' WHERE id = $1", id)
		wantCode(t, err, codeRestrictViolation)
		wantRowUnchanged(t, d, "decisions.decision", id, before)

		err = statement(t, d, roleAuthorizer, insertDecisionSQL, newID(), midMonth(added), newID())
		wantCode(t, err, codeForeignKeyViolation)
	})

	t.Run("only the registry role runs the function", func(t *testing.T) {
		ctx := t.Context()
		err := d.AsRole(t, roleAuthorizer, func(tx pgx.Tx) error {
			_, err := ensurePartitions(ctx, tx, 3)
			return err
		})
		wantPermissionDenied(t, err)
	})

	t.Run("the function refuses an unreasonable range", func(t *testing.T) {
		ctx := t.Context()
		before := allStrings(t, d, partitionsSQL)
		err := d.AsRole(t, roleRegistry, func(tx pgx.Tx) error {
			_, err := ensurePartitions(ctx, tx, 25)
			return err
		})
		wantCode(t, err, codeRaisedException)
		wantStrings(t, "partitions after a refused range", allStrings(t, d, partitionsSQL), before)
	})

	t.Run("the function's search path is fixed", func(t *testing.T) {
		var config []string
		err := d.Pool.QueryRow(t.Context(), `
			SELECT proconfig FROM pg_proc
			WHERE oid = 'decisions.ensure_partitions(int)'::regprocedure`).Scan(&config)
		if err != nil {
			t.Fatalf("read proconfig: %v", err)
		}
		found := slices.ContainsFunc(config, func(setting string) bool {
			return strings.ReplaceAll(setting, " ", "") == "search_path=pg_catalog,pg_temp"
		})
		if !found {
			t.Fatalf("want search_path set to pg_catalog, pg_temp, got %q", config)
		}
	})

	t.Run("the registry role cannot add a partition directly", func(t *testing.T) {
		deniedAs(t, d, roleRegistry, `
			CREATE TABLE decisions.decision_2098_01 PARTITION OF decisions.decision
			FOR VALUES FROM ('2098-01-01 00:00:00+00') TO ('2098-02-01 00:00:00+00')`)
	})
}

func TestNothingReferencesTheDecisionLogByForeignKey(t *testing.T) {
	d := dbtest.New(t)

	t.Run("an approval before its decision exists", func(t *testing.T) {
		ctx := t.Context()
		actor := newPrincipal(t, d, "declared")
		mustAsRole(t, d, roleRegistry, func(tx pgx.Tx) error {
			return execOne(ctx, tx, `
				INSERT INTO approvals.approval
				  (id, status, requested_at, expires_at, actor_id, action, pending_decision_id, created_at, updated_at)
				VALUES ($1, 'pending', now(), now() + interval '1 hour', $2, 'invoke', $3, now(), now())`,
				newID(), actor, newID())
		})
	})

	t.Run("no foreign key targets the log", func(t *testing.T) {
		wantStrings(t, "foreign keys to the log", allStrings(t, d, `
			SELECT conname::text FROM pg_constraint
			WHERE contype = 'f'
			  AND (confrelid = 'decisions.decision'::regclass
			       OR confrelid IN (SELECT inhrelid FROM pg_inherits
			                        WHERE inhparent = 'decisions.decision'::regclass))`), nil)
	})
}
