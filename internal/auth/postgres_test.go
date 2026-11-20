package auth_test

import (
	"crypto/sha256"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/auth"
	"github.com/Type-B-Digital/auro/internal/auth/authtest"
	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/identity"
)

const pgIssuer = "http://127.0.0.1:8081/realms/auro"

func pgPerson() identity.Claims {
	return identity.Claims{Issuer: pgIssuer, Subject: "northwind-" + uuid.NewString(), Name: "Jamie Ward", HasName: true}
}

func newSession(roles ...string) auth.NewSession {
	id := sha256.Sum256([]byte(uuid.NewString()))
	return auth.NewSession{ID: id[:], Roles: roles, Lifetime: 8 * time.Hour}
}

func TestPostgres(t *testing.T) {
	d := dbtest.New(t)
	store := auth.NewPostgres(d.PoolAs(t, "auro_registry"))
	count := func(t *testing.T, sql string, args ...any) int {
		t.Helper()
		var n int
		if err := d.Pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	exec := func(t *testing.T, sql string, args ...any) {
		t.Helper()
		if _, err := d.Pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("a sign-in and its session", func(t *testing.T) {
		c, s := pgPerson(), newSession()
		principalID, err := store.SignIn(t.Context(), c, s)
		if err != nil {
			t.Fatal(err)
		}
		got, err := store.Session(t.Context(), s.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.PrincipalID != principalID || got.DisplayName != "Jamie Ward" || got.Subject != c.Subject ||
			got.Retired || got.Roles == nil || len(got.Roles) != 0 {
			t.Errorf("got %+v", got)
		}
		if !got.LastSeenAt.Equal(got.ExpiresAt.Add(-8*time.Hour)) || got.Now.Before(got.LastSeenAt) {
			t.Errorf("last seen %s, expires %s, now %s", got.LastSeenAt, got.ExpiresAt, got.Now)
		}
		if n := count(t, `SELECT count(*) FROM auth.session WHERE id = $1 AND data = '{}' AND expires_at - created_at = interval '8 hours'`, s.ID); n != 1 {
			t.Error("the row's data or lifetime is wrong")
		}
	})

	t.Run("roles and no name", func(t *testing.T) {
		c, s := pgPerson(), newSession("approver", "auditor")
		c.Name, c.HasName = "", false
		if _, err := store.SignIn(t.Context(), c, s); err != nil {
			t.Fatal(err)
		}
		got, err := store.Session(t.Context(), s.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got.Roles, []string{"approver", "auditor"}) || got.DisplayName != "" {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("no such session", func(t *testing.T) {
		if _, err := store.Session(t.Context(), newSession().ID); !errors.Is(err, auth.ErrNoSession) {
			t.Errorf("got %v, want ErrNoSession", err)
		}
	})

	t.Run("a retired principal", func(t *testing.T) {
		c, s := pgPerson(), newSession()
		principalID, err := store.SignIn(t.Context(), c, s)
		if err != nil {
			t.Fatal(err)
		}
		exec(t, `UPDATE registry.principal SET status = 'retired' WHERE id = $1`, principalID)
		if got, err := store.Session(t.Context(), s.ID); err != nil || !got.Retired {
			t.Errorf("got %+v, %v, want the session marked retired", got, err)
		}
		again := newSession()
		if _, err := store.SignIn(t.Context(), c, again); !errors.Is(err, auth.ErrRetired) {
			t.Errorf("got %v, want ErrRetired", err)
		}
		if n := count(t, `SELECT count(*) FROM auth.session WHERE id = $1`, again.ID); n != 0 {
			t.Error("a retired principal got a session")
		}
	})

	t.Run("touch and delete", func(t *testing.T) {
		s := newSession()
		if _, err := store.SignIn(t.Context(), pgPerson(), s); err != nil {
			t.Fatal(err)
		}
		exec(t, `UPDATE auth.session SET last_seen_at = now() - interval '5 minutes' WHERE id = $1`, s.ID)
		if err := store.Touch(t.Context(), s.ID); err != nil {
			t.Fatal(err)
		}
		if got, _ := store.Session(t.Context(), s.ID); got.Now.Sub(got.LastSeenAt) > time.Minute {
			t.Errorf("last_seen_at is %s old after Touch", got.Now.Sub(got.LastSeenAt))
		}
		if h, err := store.Delete(t.Context(), s.ID); err != nil || h != (identity.LogoutHints{}) {
			t.Fatalf("Delete = %+v, %v, want no hints", h, err)
		}
		if h, err := store.Delete(t.Context(), s.ID); err != nil || h != (identity.LogoutHints{}) {
			t.Errorf("deleting a deleted session: %+v, %v", h, err)
		}
		if _, err := store.Session(t.Context(), s.ID); !errors.Is(err, auth.ErrNoSession) {
			t.Errorf("got %v after Delete", err)
		}
	})

	t.Run("the hints come back as the row goes", func(t *testing.T) {
		for _, want := range []identity.LogoutHints{
			{IDToken: "northwind-id-token", LogoutHint: "northwind-hint-0001"},
			{IDToken: "northwind-id-token"},
			{LogoutHint: "northwind-hint-0001"},
			{},
		} {
			s := newSession()
			s.Hints = want
			if _, err := store.SignIn(t.Context(), pgPerson(), s); err != nil {
				t.Fatal(err)
			}
			if n := count(t, `SELECT count(*) FROM auth.session WHERE id = $1 AND (id_token IS NULL) = $2 AND (logout_hint IS NULL) = $3`,
				s.ID, want.IDToken == "", want.LogoutHint == ""); n != 1 {
				t.Errorf("%+v: an empty hint isn't stored as null, or a hint is missing", want)
			}
			if h, err := store.Delete(t.Context(), s.ID); err != nil || h != want {
				t.Errorf("Delete = %+v, %v, want %+v", h, err, want)
			}
		}
	})

	t.Run("expired sessions go at the next sign-in", func(t *testing.T) {
		old := newSession()
		if _, err := store.SignIn(t.Context(), pgPerson(), old); err != nil {
			t.Fatal(err)
		}
		exec(t, `UPDATE auth.session SET expires_at = now() - interval '1 minute' WHERE id = $1`, old.ID)
		if _, err := store.SignIn(t.Context(), pgPerson(), newSession()); err != nil {
			t.Fatal(err)
		}
		if n := count(t, `SELECT count(*) FROM auth.session WHERE id = $1`, old.ID); n != 0 {
			t.Error("the expired session is still there")
		}
	})

	t.Run("groups only when the claims carry them", func(t *testing.T) {
		groupID := uuid.Must(uuid.NewV7())
		exec(t, `INSERT INTO registry."group" (id, key, source, status, created_at, updated_at)
			VALUES ($1, $2, 'declared', 'active', now(), now())`, groupID, "repairs-"+uuid.NewString())
		exec(t, `INSERT INTO registry.group_mapping VALUES ($1, $2, 'repairs-leads')`, groupID, pgIssuer)
		members := func(t *testing.T, principalID uuid.UUID) int {
			return count(t, `SELECT count(*) FROM registry.group_member WHERE group_id = $1 AND principal_id = $2`, groupID, principalID)
		}

		c := pgPerson()
		c.Groups, c.HasGroups = []string{"repairs-leads"}, true
		principalID, err := store.SignIn(t.Context(), c, newSession())
		if err != nil {
			t.Fatal(err)
		}
		if n := members(t, principalID); n != 1 {
			t.Fatalf("%d rows after a sign-in with the group, want 1", n)
		}
		c.Groups, c.HasGroups = nil, false
		if _, err := store.SignIn(t.Context(), c, newSession()); err != nil {
			t.Fatal(err)
		}
		if n := members(t, principalID); n != 1 {
			t.Errorf("%d rows after a sign-in with no groups claim, want it left at 1", n)
		}
	})

	t.Run("a failure leaves nothing behind", func(t *testing.T) {
		exec(t, `REVOKE INSERT ON auth.session FROM auro_registry`)
		c := pgPerson()
		_, err := store.SignIn(t.Context(), c, newSession())
		exec(t, `GRANT INSERT ON auth.session TO auro_registry`)
		if err == nil {
			t.Fatal("the sign-in succeeded with no INSERT on auth.session")
		}
		if n := count(t, `SELECT count(*) FROM registry.principal_identity WHERE subject = $1`, c.Subject); n != 0 {
			t.Errorf("%d identities left behind", n)
		}
	})

	t.Run("the service on Postgres", func(t *testing.T) {
		issuer := &authtest.Issuer{Claims: pgPerson(), EndSession: "https://issuer.northwind.test/logout"}
		issuer.Claims.Roles = []string{"admin"}
		svc := auth.New(store, issuer, "http://127.0.0.1:8080")

		login, _, err := svc.Begin(t.Context(), "/decisions")
		if err != nil {
			t.Fatal(err)
		}
		in, err := svc.Complete(t.Context(), login.Value(), login.State, issuer.Approve(login.State))
		if err != nil {
			t.Fatal(err)
		}
		got, err := svc.Resolve(t.Context(), in.Cookie)
		if err != nil {
			t.Fatal(err)
		}
		if got.PrincipalID != in.PrincipalID || got.DisplayName != "Jamie Ward" || !slices.Equal(got.Roles, []string{"admin"}) {
			t.Errorf("got %+v", got)
		}
		if _, err := svc.End(t.Context(), in.Cookie); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Resolve(t.Context(), in.Cookie); !errors.Is(err, auth.ErrNoSession) {
			t.Errorf("got %v after sign-out, want ErrNoSession", err)
		}
	})
}
