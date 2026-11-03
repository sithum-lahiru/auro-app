//go:build acceptance

package datamodel

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
)

func TestObservedRowsOnlyForTheAuthorizer(t *testing.T) {
	d := dbtest.New(t)

	t.Run("the Authorizer still reads every principal", func(t *testing.T) {
		ctx := t.Context()
		declared, observed := newID(), newID()
		commitAsRole(t, d, roleRegistry, func(tx pgx.Tx) error {
			if err := execOne(ctx, tx, insertPrincipalSQL, declared, "person:northwind-"+declared, "declared"); err != nil {
				return err
			}
			return execOne(ctx, tx, insertPrincipalSQL, observed, nil, "observed")
		})
		mustAsRole(t, d, roleAuthorizer, func(tx pgx.Tx) error {
			got, err := selectStrings(ctx, tx, `
				SELECT source::text FROM registry.principal
				WHERE id::text = ANY($1::text[])
				ORDER BY 1`, []string{declared, observed})
			if err != nil {
				return err
			}
			return sameStrings("principals the Authorizer sees", got, []string{"declared", "observed"})
		})
	})

	t.Run("the registry role is unrestricted", func(t *testing.T) {
		ctx := t.Context()
		id := newID()
		mustAsRole(t, d, roleRegistry, func(tx pgx.Tx) error {
			if err := execOne(ctx, tx, insertPrincipalSQL, id, "person:northwind-"+id, "declared"); err != nil {
				return err
			}
			if err := execOne(ctx, tx, `UPDATE registry.principal SET display_name = 'Northwind Tenancy Lead' WHERE id = $1`, id); err != nil {
				return err
			}
			return wantCount(ctx, tx, 1, `
				SELECT count(*) FROM registry.principal
				WHERE id = $1 AND display_name = 'Northwind Tenancy Lead'`, id)
		})
	})

	t.Run("an observed principal", func(t *testing.T) {
		ctx := t.Context()
		id := newID()
		mustAsRole(t, d, roleAuthorizer, func(tx pgx.Tx) error {
			if err := execOne(ctx, tx, insertPrincipalSQL, id, nil, "observed"); err != nil {
				return err
			}
			return execOne(ctx, tx, insertIdentitySQL, newID(), id, northwindIssuer, newID(), "observed")
		})
	})

	t.Run("a declared principal", func(t *testing.T) {
		id := newID()
		wantRLSViolation(t, statement(t, d, roleAuthorizer, insertPrincipalSQL, id, "person:northwind-"+id, "declared"))
	})

	// Not a scenario: the requirement says only 'observed', so 'seeded' is refused too.
	t.Run("a seeded principal", func(t *testing.T) {
		id := newID()
		wantRLSViolation(t, statement(t, d, roleAuthorizer, insertPrincipalSQL, id, "person:northwind-"+id, "seeded"))
	})

	t.Run("an observed principal with a key", func(t *testing.T) {
		id := newID()
		wantRLSViolation(t, statement(t, d, roleAuthorizer, insertPrincipalSQL, id, "person:northwind-"+id, "observed"))
	})

	t.Run("an identity on a declared principal", func(t *testing.T) {
		principal := newPrincipal(t, d, "declared")
		err := statement(t, d, roleAuthorizer, insertIdentitySQL, newID(), principal, northwindIssuer, newID(), "observed")
		wantRLSViolation(t, err)
	})

	// Not a scenario: the same requirement sentence, for the identity's own source.
	t.Run("a declared identity on an observed principal", func(t *testing.T) {
		principal := newPrincipal(t, d, "observed")
		err := statement(t, d, roleAuthorizer, insertIdentitySQL, newID(), principal, northwindIssuer, newID(), "declared")
		wantRLSViolation(t, err)
	})

	t.Run("no updates", func(t *testing.T) {
		principal := newPrincipal(t, d, "observed")
		deniedAs(t, d, roleAuthorizer, `UPDATE registry.principal SET display_name = 'rewritten' WHERE id = $1`, principal)
	})
}
