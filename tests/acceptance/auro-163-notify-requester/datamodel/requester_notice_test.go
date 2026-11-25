//go:build acceptance

// Package datamodel holds the locked acceptance tests of AURO-163's data-model
// delta, written from the plan before any code exists (ADR-007, ADR-008). They
// run SQL under each role on a dbtest database loaded with the Northwind seed,
// as AURO-28's grants tests do, and use only names already on develop, so they
// compile before the change and verify its migration from group 1 (tasks.md,
// 1.2).
//
// The Test is the delta's one requirement, and each subtest one of its
// scenarios, by name.
package datamodel

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

const (
	roleRegistry   = "auro_registry"
	roleAuthorizer = "auro_authorizer"
)

// seedIssuer is the fictional issuer the seed puts its people under, as AURO-28's
// locked tests set it.
const seedIssuer = "https://id.northwind.test/realms/auro"

// Requirement: One requester notice per approval, read only by the registry.
func TestOneRequesterNoticePerApprovalReadOnlyByTheRegistry(t *testing.T) {
	d := dbtest.New(t)
	setSeedIssuer(t, d, seedIssuer)
	d.Seed(t)
	principal := func(key string) string {
		return queryString(t, d, `SELECT id::text FROM registry.principal WHERE key = $1::text`, key)
	}
	helper, maya, jordan := principal("applicant-helper"), principal("maya.chen"), principal("jordan.blake")

	t.Run("a second notice", func(t *testing.T) {
		ctx := t.Context()
		approval := newID().String()
		var firstErr error
		err := d.AsRole(t, roleRegistry, func(tx pgx.Tx) error {
			// An approval Jordan Blake approved for the Applicant helper acting for
			// Maya Chen, and its one notice, as Decide writes them.
			if _, err := tx.Exec(ctx, `
				INSERT INTO approvals.approval (id, status, requested_at, expires_at, decided_at, decided_by_id,
				  actor_id, on_behalf_of_id, action, created_at, updated_at)
				VALUES ($1::uuid, 'approved', now(), now() + interval '1 day', now(), $2::uuid,
				  $3::uuid, $4::uuid, 'call', now(), now())`,
				approval, jordan, helper, maya); err != nil {
				firstErr = fmt.Errorf("insert the approval: %w", err)
				return firstErr
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO approvals.requester_notice (id, approval_id, person_id, created_at)
				VALUES ($1::uuid, $2::uuid, $3::uuid, now())`,
				newID().String(), approval, maya); err != nil {
				firstErr = fmt.Errorf("insert the approval's first notice: %w", err)
				return firstErr
			}
			// The second, with an id of its own, so only the approval can clash.
			_, err := tx.Exec(ctx, `
				INSERT INTO approvals.requester_notice (id, approval_id, person_id, created_at)
				VALUES ($1::uuid, $2::uuid, $3::uuid, now())`,
				newID().String(), approval, maya)
			return err
		})
		if firstErr != nil {
			t.Fatalf("setup, as %s: %v", roleRegistry, firstErr)
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) {
			t.Fatalf("a second notice for the approval: want the unique constraint's error, got %v", err)
		}
		if pgErr.Code != "23505" {
			t.Errorf("a second notice for the approval failed with %s (%s), want 23505, a unique violation", pgErr.Code, pgErr.Message)
		}
	})

	t.Run("the grants", func(t *testing.T) {
		wantPrivileges(t, d, roleRegistry, "approvals.requester_notice", "SIU")
		wantPrivileges(t, d, roleAuthorizer, "approvals.requester_notice", "")
		// Not a scenario: the requirement's own words, "SHALL NOT be readable by
		// auro_authorizer", tried as a statement.
		err := d.AsRole(t, roleAuthorizer, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), `SELECT count(*) FROM approvals.requester_notice`)
			return err
		})
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" || !strings.Contains(pgErr.Message, "permission denied") {
			t.Errorf("as %s, reading approvals.requester_notice: want permission denied, got %v", roleAuthorizer, err)
		}
	})
}

// privilegesSQL spells out what a role holds on a table: Select, Insert, Update,
// Delete, Truncate, References and triGger, in that order, as AURO-67's and
// AURO-28's locked tests read it.
const privilegesSQL = `
	SELECT concat(
	  CASE WHEN has_any_column_privilege($1::name, $2::text, 'SELECT') THEN 'S' END,
	  CASE WHEN has_any_column_privilege($1::name, $2::text, 'INSERT') THEN 'I' END,
	  CASE WHEN has_any_column_privilege($1::name, $2::text, 'UPDATE') THEN 'U' END,
	  CASE WHEN has_table_privilege($1::name, $2::text, 'DELETE') THEN 'D' END,
	  CASE WHEN has_table_privilege($1::name, $2::text, 'TRUNCATE') THEN 'T' END,
	  CASE WHEN has_any_column_privilege($1::name, $2::text, 'REFERENCES') THEN 'R' END,
	  CASE WHEN has_table_privilege($1::name, $2::text, 'TRIGGER') THEN 'G' END
	)`

func wantPrivileges(t *testing.T, d *dbtest.DB, role, table, want string) {
	t.Helper()
	if held := queryString(t, d, privilegesSQL, role, table); held != want {
		t.Errorf("%s on %s: holds %q, want %q", role, table, held, want)
	}
}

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

// setSeedIssuer makes the Northwind seed put its people under issuer.
func setSeedIssuer(t *testing.T, d *dbtest.DB, issuer string) {
	t.Helper()
	name := queryString(t, d, `SELECT current_database()::text`)
	mustExec(t, d, `ALTER DATABASE `+pgx.Identifier{name}.Sanitize()+` SET auro.seed_issuer = '`+
		strings.ReplaceAll(issuer, "'", "''")+`'`)
}

// newID is a new UUIDv7, as Auro's ids are.
func newID() uuid.UUID {
	return uuid.Must(uuid.NewV7())
}
