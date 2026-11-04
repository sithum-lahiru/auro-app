// Package registry holds Auro's principals, their identities and their groups
// (ADR-012, docs/data-model.md). Its functions join the caller's transaction, so
// a sign-in is one transaction across this area and internal/auth.
package registry

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Type-B-Digital/auro/internal/identity"
	"github.com/Type-B-Digital/auro/internal/registry/internal/queries"
)

// ErrRetired is what EnsurePrincipal returns for a retired principal.
var ErrRetired = errors.New("registry: principal retired")

// EnsurePrincipal resolves claims to one principal by issuer and subject, never by
// email. A subject seen for the first time becomes an observed person with one
// identity. A known one has its identity's last_seen_at set and, if the principal
// is observed and the claims carry a name, its display name refreshed; seeded and
// declared names stay. It returns ErrRetired for a retired principal.
func EnsurePrincipal(ctx context.Context, tx pgx.Tx, c identity.Claims) (principalID, identityID uuid.UUID, err error) {
	q := queries.New(tx)
	if err := q.LockSubject(ctx, queries.LockSubjectParams{Issuer: c.Issuer, Subject: c.Subject}); err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("registry: lock the subject: %w", err)
	}

	known, err := q.TouchIdentity(ctx, queries.TouchIdentityParams{Issuer: c.Issuer, Subject: c.Subject})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return addPerson(ctx, q, c)
	case err != nil:
		return uuid.Nil, uuid.Nil, fmt.Errorf("registry: find the identity: %w", err)
	case known.Status == "retired":
		return uuid.Nil, uuid.Nil, ErrRetired
	}
	if known.Source == queries.VocabObjectSourceObserved && c.HasName {
		err := q.RenameObservedPerson(ctx, queries.RenameObservedPersonParams{ID: known.PrincipalID, DisplayName: &c.Name})
		if err != nil {
			return uuid.Nil, uuid.Nil, fmt.Errorf("registry: refresh the display name: %w", err)
		}
	}
	return known.PrincipalID, known.IdentityID, nil
}

func addPerson(ctx context.Context, q *queries.Queries, c identity.Claims) (principalID, identityID uuid.UUID, err error) {
	if principalID, err = uuid.NewV7(); err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	if identityID, err = uuid.NewV7(); err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	var name *string
	if c.HasName {
		name = &c.Name
	}
	if err := q.InsertObservedPerson(ctx, queries.InsertObservedPersonParams{ID: principalID, DisplayName: name}); err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("registry: add the principal: %w", err)
	}
	err = q.InsertObservedIdentity(ctx, queries.InsertObservedIdentityParams{
		ID: identityID, PrincipalID: principalID, Issuer: c.Issuer, Subject: c.Subject,
	})
	if err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("registry: add the identity: %w", err)
	}
	return principalID, identityID, nil
}

// ReplaceObservedGroups sets the principal's observed memberships under issuer to
// the active groups that values map to in registry.group_mapping: one row per
// group, and nothing for an unmapped value or a retired group. Seeded and declared rows, and rows another issuer
// asserted, stay. Call it only when the claims carry groups, because Entra leaves
// the claim out when there are too many.
func ReplaceObservedGroups(ctx context.Context, tx pgx.Tx, principalID uuid.UUID, issuer string, values []string) error {
	q := queries.New(tx)
	if err := q.DeleteObservedGroups(ctx, queries.DeleteObservedGroupsParams{PrincipalID: principalID, Issuer: issuer}); err != nil {
		return fmt.Errorf("registry: remove the observed groups: %w", err)
	}
	err := q.InsertObservedGroups(ctx, queries.InsertObservedGroupsParams{
		PrincipalID: principalID, Issuer: issuer, ClaimValues: values,
	})
	if err != nil {
		return fmt.Errorf("registry: add the observed groups: %w", err)
	}
	return nil
}
