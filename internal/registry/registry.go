// Package registry holds Auro's principals, their identities and their groups
// (ADR-012, docs/data-model.md). Its sign-in functions join the caller's
// transaction, so a sign-in is one transaction across this area and internal/auth.
package registry

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/identity"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/registry/internal/queries"
)

// ErrRetired is what EnsurePrincipal returns for a retired principal.
var ErrRetired = errors.New("registry: principal retired")

// ErrNotAPerson is what EnsurePrincipal returns for an active principal that
// isn't a person: an agent, a vendor agent or an app.
var ErrNotAPerson = errors.New("registry: principal isn't a person")

// ErrConnectUnusable is what EnsureConnect returns when the connect principal
// exists but isn't an active app.
var ErrConnectUnusable = errors.New("registry: the connect principal isn't an active app")

// EnsureConnect returns the id of Connect's principal, the app with key connect,
// and creates it as seeded and active if it's missing. One that exists is never
// changed, so a retired one stays retired: EnsureConnect returns
// ErrConnectUnusable for it, and for a connect principal of any other type. It
// joins no caller's transaction and needs none of its own: the insert does
// nothing when the row exists, and the read that follows sees whichever row won.
func EnsureConnect(ctx context.Context, pool *pgxpool.Pool) (uuid.UUID, error) {
	q := queries.New(pool)
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	if err := q.InsertConnect(ctx, id); err != nil {
		return uuid.Nil, fmt.Errorf("registry: add the connect principal: %w", err)
	}
	p, err := q.GetConnect(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("registry: read the connect principal: %w", err)
	}
	if p.Type != queries.VocabPrincipalTypeApp || p.Status != "active" {
		return uuid.Nil, fmt.Errorf("%w: its type is %s and its status %s, and Auro never changes either", ErrConnectUnusable, p.Type, p.Status)
	}
	return p.ID, nil
}

// ErrTeamsBotUnusable is what EnsureTeamsBot returns when the teams-bot
// principal exists but isn't an active app.
var ErrTeamsBotUnusable = errors.New("registry: the teams-bot principal isn't an active app")

// EnsureTeamsBot returns the id of the Teams bot's principal, the app with key
// teams-bot, and creates it as seeded and active if it's missing, as
// EnsureConnect does for Connect (AURO-28). One that exists is never changed,
// so a retired one, or one of another type, is ErrTeamsBotUnusable.
func EnsureTeamsBot(ctx context.Context, pool *pgxpool.Pool) (uuid.UUID, error) {
	q := queries.New(pool)
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	if err := q.InsertTeamsBot(ctx, id); err != nil {
		return uuid.Nil, fmt.Errorf("registry: add the teams-bot principal: %w", err)
	}
	p, err := q.GetTeamsBot(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("registry: read the teams-bot principal: %w", err)
	}
	if p.Type != queries.VocabPrincipalTypeApp || p.Status != "active" {
		return uuid.Nil, fmt.Errorf("%w: its type is %s and its status %s, and Auro never changes either", ErrTeamsBotUnusable, p.Type, p.Status)
	}
	return p.ID, nil
}

// ConnectActive returns ErrConnectUnusable unless id is still Connect's principal,
// an active app. It joins the caller's transaction, so a Connect operation reads
// it first and writes nothing once someone has retired the principal. The nil
// UUID, when no token is configured, is never active.
func ConnectActive(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	ok, err := queries.New(tx).ConnectIsActive(ctx, id)
	if err != nil {
		return fmt.Errorf("registry: read the connect principal: %w", err)
	}
	if !ok {
		return ErrConnectUnusable
	}
	return nil
}

// EnsurePrincipal resolves claims to one principal by issuer and subject, never by
// email. A subject seen for the first time becomes an observed person with one
// identity. A known one has its identity's last_seen_at set and, if the principal
// is observed and the claims carry a name, its display name refreshed; seeded and
// declared names stay. It returns ErrRetired for a retired principal, and
// ErrNotAPerson for an active one that isn't a person.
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
	case known.Type != queries.VocabPrincipalTypePerson:
		return uuid.Nil, uuid.Nil, ErrNotAPerson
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

// DB is a pool or a transaction: the three methods sqlc's DBTX has.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// FindPrincipal is whoever holds issuer and subject, whatever their type or
// status, read only. found is false when nobody does. It never takes the
// principal's type into account: the gateway sends every actor as an agent,
// while the registry may hold it as a vendor agent. ObservePrincipal reads
// through it, so a lookup and a row always name the same principal.
func FindPrincipal(ctx context.Context, db DB, issuer, subject string) (id uuid.UUID, found bool, err error) {
	id, err = queries.New(db).PrincipalByIdentity(ctx, queries.PrincipalByIdentityParams{Issuer: issuer, Subject: subject})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return uuid.Nil, false, nil
	case err != nil:
		return uuid.Nil, false, fmt.Errorf("registry: find the identity: %w", err)
	}
	return id, true, nil
}

// ObservePrincipal returns the principal an issuer and subject belong to,
// whatever its status. A retired principal's id comes back where
// EnsurePrincipal returns ErrRetired, because its decisions are still
// recorded under it, and the rules are what deny it. When nobody holds that
// identity, it takes the subject's lock, as EnsurePrincipal does, then
// inserts an observed principal of typ and an observed identity of kind. It
// reads and inserts only, because auro_authorizer can't update registry. Its
// transaction must be READ COMMITTED, Postgres's default, so the read after the
// lock sees an identity another transaction committed while this one waited.
func ObservePrincipal(ctx context.Context, tx pgx.Tx, typ policy.PrincipalType, issuer, subject, kind string) (uuid.UUID, error) {
	q := queries.New(tx)
	find := func() (uuid.UUID, bool, error) { return FindPrincipal(ctx, tx, issuer, subject) }

	// A known identity takes no lock, so its decisions never wait for each other.
	if id, found, err := find(); found || err != nil {
		return id, err
	}
	// Whoever else is adding this identity, a sign-in or another decision, holds
	// the lock until it commits, so the second read finds its row.
	if err := q.LockSubject(ctx, queries.LockSubjectParams{Issuer: issuer, Subject: subject}); err != nil {
		return uuid.Nil, fmt.Errorf("registry: lock the subject: %w", err)
	}
	if id, found, err := find(); found || err != nil {
		return id, err
	}

	principalID, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	identityID, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	err = q.InsertObservedPrincipal(ctx, queries.InsertObservedPrincipalParams{ID: principalID, Type: queries.VocabPrincipalType(typ)})
	if err != nil {
		return uuid.Nil, fmt.Errorf("registry: add the principal: %w", err)
	}
	err = q.InsertObservedIdentityOfKind(ctx, queries.InsertObservedIdentityOfKindParams{
		ID: identityID, PrincipalID: principalID, Issuer: issuer, Subject: subject, Kind: kind,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("registry: add the identity: %w", err)
	}
	return principalID, nil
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

// ResourceIDs maps each key that names a resource to its id, joining the
// caller's transaction. A key that names none is left out.
func ResourceIDs(ctx context.Context, tx pgx.Tx, keys []string) (map[string]uuid.UUID, error) {
	rows, err := queries.New(tx).ResourceIDsByKey(ctx, keys)
	if err != nil {
		return nil, fmt.Errorf("registry: look up the resources: %w", err)
	}
	ids := make(map[string]uuid.UUID, len(rows))
	for _, r := range rows {
		ids[r.Key] = r.ID
	}
	return ids, nil
}
