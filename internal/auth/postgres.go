package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/auth/internal/queries"
	"github.com/Type-B-Digital/auro/internal/identity"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// Postgres is the Store that ships: sessions in auth.session, and people through
// internal/registry, connected as auro_registry.
type Postgres struct {
	pool *pgxpool.Pool
}

var _ Store = (*Postgres)(nil)

func NewPostgres(pool *pgxpool.Pool) *Postgres {
	return &Postgres{pool: pool}
}

// SignIn is one transaction: the principal, its observed groups when the claims
// carry them, expired sessions removed, and the new session. Any failure leaves
// nothing behind.
func (p *Postgres) SignIn(ctx context.Context, c identity.Claims, s NewSession) (uuid.UUID, error) {
	var principalID uuid.UUID
	err := pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		pid, identityID, err := registry.EnsurePrincipal(ctx, tx, c)
		switch {
		case errors.Is(err, registry.ErrRetired):
			return ErrRetired
		case errors.Is(err, registry.ErrNotAPerson):
			return ErrNotAPerson
		case err != nil:
			return err
		}
		if c.HasGroups {
			if err := registry.ReplaceObservedGroups(ctx, tx, pid, c.Issuer, c.Groups); err != nil {
				return err
			}
		}

		q := queries.New(tx)
		// Until internal/jobs exists, each sign-in clears what has expired.
		if err := q.DeleteExpiredSessions(ctx); err != nil {
			return fmt.Errorf("auth: delete expired sessions: %w", err)
		}
		roles := s.Roles
		if roles == nil {
			roles = []string{} // the column is NOT NULL, and pgx sends a nil slice as NULL
		}
		err = q.InsertSession(ctx, queries.InsertSessionParams{
			ID: s.ID, PrincipalID: pid, IdentityID: identityID, Roles: roles,
			LifetimeSeconds: s.Lifetime.Seconds(),
			IDToken:         s.Hints.IDToken, LogoutHint: s.Hints.LogoutHint,
		})
		if err != nil {
			return fmt.Errorf("auth: insert the session: %w", err)
		}
		principalID = pid
		return nil
	})
	return principalID, err
}

func (p *Postgres) Session(ctx context.Context, id []byte) (StoredSession, error) {
	row, err := queries.New(p.pool).GetSession(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return StoredSession{}, ErrNoSession
	}
	if err != nil {
		return StoredSession{}, err
	}
	s := StoredSession{
		PrincipalID: row.PrincipalID,
		Subject:     row.Subject,
		Retired:     row.Retired,
		Roles:       row.Roles,
		ExpiresAt:   row.ExpiresAt,
		LastSeenAt:  row.LastSeenAt,
		Now:         row.Now,
	}
	if row.DisplayName != nil {
		s.DisplayName = *row.DisplayName
	}
	return s, nil
}

func (p *Postgres) Touch(ctx context.Context, id []byte) error {
	return queries.New(p.pool).TouchSession(ctx, id)
}

func (p *Postgres) Delete(ctx context.Context, id []byte) (identity.LogoutHints, error) {
	row, err := queries.New(p.pool).DeleteSession(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.LogoutHints{}, nil
	}
	if err != nil {
		return identity.LogoutHints{}, err
	}
	var h identity.LogoutHints
	if row.IDToken != nil {
		h.IDToken = *row.IDToken
	}
	if row.LogoutHint != nil {
		h.LogoutHint = *row.LogoutHint
	}
	return h, nil
}
