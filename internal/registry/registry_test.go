package registry_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Type-B-Digital/auro/internal/db/dbtest"
	"github.com/Type-B-Digital/auro/internal/identity"
	"github.com/Type-B-Digital/auro/internal/policy"
	"github.com/Type-B-Digital/auro/internal/registry"
)

// issuer is the one the Northwind seed uses on a laptop.
const issuer = "http://127.0.0.1:8081/realms/auro"

func person(subject, name string) identity.Claims {
	return identity.Claims{Issuer: issuer, Subject: subject, Name: name, HasName: name != ""}
}

func ensure(t *testing.T, pool *pgxpool.Pool, c identity.Claims) (principalID, identityID uuid.UUID, err error) {
	t.Helper()
	err = pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
		principalID, identityID, err = registry.EnsurePrincipal(t.Context(), tx, c)
		return err
	})
	return principalID, identityID, err
}

func mustEnsure(t *testing.T, pool *pgxpool.Pool, c identity.Claims) (principalID, identityID uuid.UUID) {
	t.Helper()
	principalID, identityID, err := ensure(t, pool, c)
	if err != nil {
		t.Fatal(err)
	}
	return principalID, identityID
}

func count(t *testing.T, d *dbtest.DB, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := d.Pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func name(t *testing.T, d *dbtest.DB, principalID uuid.UUID) *string {
	t.Helper()
	var n *string
	if err := d.Pool.QueryRow(t.Context(), `SELECT display_name FROM registry.principal WHERE id = $1`, principalID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestEnsurePrincipal(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	pool := d.PoolAs(t, "auro_registry")

	t.Run("a first sign-in", func(t *testing.T) {
		principalID, identityID := mustEnsure(t, pool, person("northwind-robin", "Robin Hale"))

		var kind, source, status, iKind, iSource string
		var keyNull, firstSeen, lastSeen bool
		err := d.Pool.QueryRow(t.Context(), `
			SELECT p.type::text, p.source::text, p.status, p.key IS NULL, p.first_seen_at IS NOT NULL,
			       i.kind, i.source::text, i.last_seen_at IS NOT NULL
			FROM registry.principal p JOIN registry.principal_identity i ON i.principal_id = p.id
			WHERE p.id = $1 AND i.id = $2 AND i.issuer = $3 AND i.subject = 'northwind-robin'`,
			principalID, identityID, issuer).Scan(&kind, &source, &status, &keyNull, &firstSeen, &iKind, &iSource, &lastSeen)
		if err != nil {
			t.Fatal(err)
		}
		if kind != "person" || source != "observed" || status != "active" || !keyNull || !firstSeen ||
			iKind != "oidc" || iSource != "observed" || !lastSeen {
			t.Errorf("got %s %s %s key null %v first seen %v, identity %s %s last seen %v",
				kind, source, status, keyNull, firstSeen, iKind, iSource, lastSeen)
		}
		if got := name(t, d, principalID); got == nil || *got != "Robin Hale" {
			t.Errorf("display_name is %v", got)
		}

		again, againIdentity := mustEnsure(t, pool, person("northwind-robin", "Robin Hale"))
		if again != principalID || againIdentity != identityID {
			t.Error("a second sign-in resolved to another principal or identity")
		}
	})

	t.Run("an observed name", func(t *testing.T) {
		principalID, _ := mustEnsure(t, pool, person("northwind-sam", ""))
		if got := name(t, d, principalID); got != nil {
			t.Errorf("display_name is %q with no name claim, want null", *got)
		}
		mustEnsure(t, pool, person("northwind-sam", "Sam Okafor"))
		mustEnsure(t, pool, person("northwind-sam", ""))
		if got := name(t, d, principalID); got == nil || *got != "Sam Okafor" {
			t.Errorf("display_name is %v, want Sam Okafor kept when the claim goes missing", got)
		}
	})

	t.Run("a seeded person", func(t *testing.T) {
		var seeded uuid.UUID
		var subject string
		err := d.Pool.QueryRow(t.Context(), `
			SELECT p.id, i.subject FROM registry.principal p
			JOIN registry.principal_identity i ON i.principal_id = p.id
			WHERE p.key = 'maya.chen' AND i.issuer = $1`, issuer).Scan(&seeded, &subject)
		if err != nil {
			t.Fatal(err)
		}
		before := count(t, d, `SELECT count(*) FROM registry.principal`)

		principalID, _ := mustEnsure(t, pool, person(subject, "M. Chen"))
		if principalID != seeded {
			t.Errorf("resolved to %s, want the seeded %s", principalID, seeded)
		}
		if after := count(t, d, `SELECT count(*) FROM registry.principal`); after != before {
			t.Errorf("registry.principal went from %d rows to %d", before, after)
		}
		if got := name(t, d, seeded); got == nil || *got != "Maya Chen" {
			t.Errorf("display_name is %v, want the seed's Maya Chen", got)
		}
	})

	t.Run("a retired principal", func(t *testing.T) {
		principalID, _ := mustEnsure(t, pool, person("northwind-casey", ""))
		if _, err := d.Pool.Exec(t.Context(), `UPDATE registry.principal SET status = 'retired' WHERE id = $1`, principalID); err != nil {
			t.Fatal(err)
		}
		if _, _, err := ensure(t, pool, person("northwind-casey", "")); !errors.Is(err, registry.ErrRetired) {
			t.Errorf("got %v, want ErrRetired", err)
		}
	})

	t.Run("a principal that isn't a person", func(t *testing.T) {
		// No seeded app has an identity, so this one is the test's own.
		app := uuid.Must(uuid.NewV7())
		_, err := d.Pool.Exec(t.Context(), `
			INSERT INTO registry.principal (id, type, key, source, status, created_at, updated_at)
			VALUES ($1, 'app', 'northwind-test-app', 'seeded', 'active', now(), now())`, app)
		if err != nil {
			t.Fatal(err)
		}
		_, err = d.Pool.Exec(t.Context(), `
			INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
			VALUES ($1, $2, $3, 'northwind-test-app', 'oidc', 'seeded', now())`, uuid.Must(uuid.NewV7()), app, issuer)
		if err != nil {
			t.Fatal(err)
		}
		rows := func() string {
			t.Helper()
			var s string
			err := d.Pool.QueryRow(t.Context(), `
				SELECT (SELECT md5(string_agg(p::text, ',' ORDER BY p.id)) FROM registry.principal p) ||
				       (SELECT md5(string_agg(i::text, ',' ORDER BY i.id)) FROM registry.principal_identity i)`).Scan(&s)
			if err != nil {
				t.Fatal(err)
			}
			return s
		}

		for _, subject := range []string{"intake-agent", "applicant-helper", "northwind-test-app"} {
			before := rows()
			if _, _, err := ensure(t, pool, person(subject, "Northwind Impostor")); !errors.Is(err, registry.ErrNotAPerson) {
				t.Errorf("%s: got %v, want ErrNotAPerson", subject, err)
			}
			if rows() != before {
				t.Errorf("%s: registry.principal or registry.principal_identity changed", subject)
			}
		}
	})

	t.Run("two tabs racing", func(t *testing.T) {
		// A lost race would leave a second principal with no identity, so each
		// round's unique name finds it.
		for round := range 5 {
			c := person("northwind-racer-"+uuid.NewString(), "Northwind Racer "+uuid.NewString())
			ids := make([]uuid.UUID, 2)
			errs := make([]error, 2)
			start := make(chan struct{})
			var wg sync.WaitGroup
			for i := range ids {
				wg.Go(func() {
					<-start
					errs[i] = pgx.BeginFunc(context.Background(), pool, func(tx pgx.Tx) error {
						var err error
						ids[i], _, err = registry.EnsurePrincipal(context.Background(), tx, c)
						return err
					})
				})
			}
			close(start)
			wg.Wait()

			if errs[0] != nil || errs[1] != nil {
				t.Fatalf("round %d: %v, %v", round, errs[0], errs[1])
			}
			if ids[0] != ids[1] {
				t.Errorf("round %d: the tabs got principals %s and %s", round, ids[0], ids[1])
			}
			if n := count(t, d, `SELECT count(*) FROM registry.principal_identity WHERE subject = $1`, c.Subject); n != 1 {
				t.Errorf("round %d: %d identities", round, n)
			}
			if n := count(t, d, `SELECT count(*) FROM registry.principal WHERE display_name = $1`, c.Name); n != 1 {
				t.Errorf("round %d: %d principals", round, n)
			}
		}
	})
}

// observe runs ObservePrincipal in a transaction of its own, as the decision
// log's writer does.
func observe(ctx context.Context, pool *pgxpool.Pool, typ policy.PrincipalType, subject, kind string) (id uuid.UUID, err error) {
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		id, err = registry.ObservePrincipal(ctx, tx, typ, issuer, subject, kind)
		return err
	})
	return id, err
}

// race runs a and b at once, and fails unless both end on one principal with
// one identity for the subject.
func race(t *testing.T, d *dbtest.DB, subject string, a, b func() (uuid.UUID, error)) {
	t.Helper()
	var ids [2]uuid.UUID
	var errs [2]error
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, f := range []func() (uuid.UUID, error){a, b} {
		wg.Go(func() {
			<-start
			ids[i], errs[i] = f()
		})
	}
	close(start)
	wg.Wait()

	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("%v, %v", errs[0], errs[1])
	}
	if ids[0] != ids[1] {
		t.Errorf("the two got principals %s and %s", ids[0], ids[1])
	}
	if n := count(t, d, `SELECT count(*) FROM registry.principal_identity WHERE subject = $1`, subject); n != 1 {
		t.Errorf("%d identities", n)
	}
}

func TestObservePrincipal(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	// As the Authorizer, so its grants and row-level security apply.
	pool := d.PoolAs(t, "auro_authorizer")
	mustObserve := func(t *testing.T, typ policy.PrincipalType, subject, kind string) uuid.UUID {
		t.Helper()
		id, err := observe(t.Context(), pool, typ, subject, kind)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}

	t.Run("an identity it knows", func(t *testing.T) {
		var seeded uuid.UUID
		var subject string
		err := d.Pool.QueryRow(t.Context(), `
			SELECT p.id, i.subject FROM registry.principal p
			JOIN registry.principal_identity i ON i.principal_id = p.id
			WHERE p.key = 'maya.chen' AND i.issuer = $1`, issuer).Scan(&seeded, &subject)
		if err != nil {
			t.Fatal(err)
		}
		before := count(t, d, `SELECT count(*) FROM registry.principal`)
		if got := mustObserve(t, policy.PrincipalPerson, subject, "oidc"); got != seeded {
			t.Errorf("resolved to %s, want the seeded %s", got, seeded)
		}
		if after := count(t, d, `SELECT count(*) FROM registry.principal`); after != before {
			t.Errorf("registry.principal went from %d rows to %d", before, after)
		}
	})

	t.Run("a new one of each type", func(t *testing.T) {
		for typ, kind := range map[policy.PrincipalType]string{
			policy.PrincipalPerson: "vendor", policy.PrincipalApp: "oidc",
			policy.PrincipalAgent: "oidc", policy.PrincipalVendorAgent: "vendor",
		} {
			subject := "northwind-new-" + string(typ)
			id := mustObserve(t, typ, subject, kind)
			var got string
			err := d.Pool.QueryRow(t.Context(), `
				SELECT concat_ws(' ', p.type, p.source, p.status, (p.key IS NULL)::text,
				                 (p.first_seen_at IS NOT NULL)::text, i.kind, i.source)
				FROM registry.principal p JOIN registry.principal_identity i ON i.principal_id = p.id
				WHERE p.id = $1 AND i.issuer = $2 AND i.subject = $3`, id, issuer, subject).Scan(&got)
			if err != nil {
				t.Fatal(err)
			}
			if want := fmt.Sprintf("%s observed active true true %s observed", typ, kind); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
			if again := mustObserve(t, typ, subject, kind); again != id {
				t.Errorf("a second call for the %s resolved to %s, want %s", typ, again, id)
			}
		}
	})

	t.Run("a retired principal's identity", func(t *testing.T) {
		id := mustObserve(t, policy.PrincipalAgent, "northwind-retired-agent", "oidc")
		if _, err := d.Pool.Exec(t.Context(), `UPDATE registry.principal SET status = 'retired', retired_at = now() WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
		if got := mustObserve(t, policy.PrincipalAgent, "northwind-retired-agent", "oidc"); got != id {
			t.Errorf("resolved to %s, want the retired principal %s", got, id)
		}
	})

	t.Run("two decisions racing", func(t *testing.T) {
		for range 5 {
			subject := "northwind-racer-" + uuid.NewString()
			decide := func() (uuid.UUID, error) {
				return observe(context.Background(), pool, policy.PrincipalVendorAgent, subject, "vendor")
			}
			race(t, d, subject, decide, decide)
		}
	})

	t.Run("a decision racing a sign-in", func(t *testing.T) {
		signIn := d.PoolAs(t, "auro_registry")
		for range 5 {
			subject := "northwind-racer-" + uuid.NewString()
			race(t, d, subject,
				func() (uuid.UUID, error) {
					return observe(context.Background(), pool, policy.PrincipalPerson, subject, "vendor")
				},
				func() (id uuid.UUID, err error) {
					err = pgx.BeginFunc(context.Background(), signIn, func(tx pgx.Tx) error {
						id, _, err = registry.EnsurePrincipal(context.Background(), tx, person(subject, ""))
						return err
					})
					return id, err
				})
		}
	})

	t.Run("only an observed row gets in", func(t *testing.T) {
		observed := mustObserve(t, policy.PrincipalAgent, "northwind-observed-agent", "oidc")
		id := uuid.Must(uuid.NewV7())
		for _, c := range []struct {
			name, sql string
			args      []any
		}{
			{"a seeded principal", `
				INSERT INTO registry.principal (id, type, source, status, created_at, updated_at)
				VALUES ($1, 'agent', 'seeded', 'active', now(), now())`, []any{id}},
			{"an observed principal with a key", `
				INSERT INTO registry.principal (id, type, key, source, status, created_at, updated_at)
				VALUES ($1, 'agent', 'northwind-shadow-agent', 'observed', 'active', now(), now())`, []any{id}},
			{"an identity on a seeded principal", `
				INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
				SELECT $1::uuid, p.id, 'urn:test:agents', 'northwind-second-door', 'vendor', 'observed', now()
				FROM registry.principal p WHERE p.key = 'intake-agent'`, []any{id}},
			{"a seeded identity", `
				INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
				VALUES ($1, $2, 'urn:test:agents', 'northwind-second-door', 'vendor', 'seeded', now())`, []any{id, observed}},
		} {
			_, err := pool.Exec(t.Context(), c.sql, c.args...)
			var refused *pgconn.PgError
			if !errors.As(err, &refused) || refused.Code != "42501" {
				t.Errorf("%s: got %v, want row-level security to refuse it", c.name, err)
			}
		}
	})
}

func TestReplaceObservedGroups(t *testing.T) {
	d := dbtest.New(t)
	pool := d.PoolAs(t, "auro_registry")
	principalID, _ := mustEnsure(t, pool, person("northwind-dana", ""))

	group := func(key string, values ...string) uuid.UUID {
		t.Helper()
		id := uuid.Must(uuid.NewV7())
		_, err := d.Pool.Exec(t.Context(), `
			INSERT INTO registry."group" (id, key, source, status, created_at, updated_at)
			VALUES ($1, $2, 'declared', 'active', now(), now())`, id, key)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range values {
			_, err := d.Pool.Exec(t.Context(), `INSERT INTO registry.group_mapping VALUES ($1, $2, $3)`, id, issuer, v)
			if err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	group("housing-officers", "housing-officers")
	lettings := group("lettings", "lettings-leads", "lettings-managers")

	replace := func(t *testing.T, values ...string) {
		t.Helper()
		err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
			return registry.ReplaceObservedGroups(t.Context(), tx, principalID, issuer, values)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	memberships := func(t *testing.T) []string {
		t.Helper()
		rows, err := d.Pool.Query(t.Context(), `
			SELECT g.key || ' ' || m.source || ' ' || m.issuer FROM registry.group_member m
			JOIN registry."group" g ON g.id = m.group_id
			WHERE m.principal_id = $1 ORDER BY 1`, principalID)
		if err != nil {
			t.Fatal(err)
		}
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	observed := func(key string) string { return key + " observed " + issuer }

	t.Run("two values for one group, and a repeated one", func(t *testing.T) {
		replace(t, "lettings-leads", "lettings-managers", "housing-officers", "housing-officers")
		if got, want := memberships(t), []string{observed("housing-officers"), observed("lettings")}; !slices.Equal(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("a retired group", func(t *testing.T) {
		retired := group("repairs-leads", "repairs-leads")
		if _, err := d.Pool.Exec(t.Context(), `UPDATE registry."group" SET status = 'retired', retired_at = now() WHERE id = $1`, retired); err != nil {
			t.Fatal(err)
		}
		replace(t, "repairs-leads", "housing-officers")
		if got, want := memberships(t), []string{observed("housing-officers")}; !slices.Equal(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("an unmapped value", func(t *testing.T) {
		replace(t, "northwind-unmapped")
		if got := memberships(t); len(got) != 0 {
			t.Errorf("got %q, want none", got)
		}
	})

	t.Run("a removal leaves other rows", func(t *testing.T) {
		replace(t, "housing-officers", "lettings-leads")
		for _, row := range [][2]string{{"declared", ""}, {"seeded", ""}, {"observed", "https://auth.northwind.test/realms/other"}} {
			_, err := d.Pool.Exec(t.Context(), `
				INSERT INTO registry.group_member (group_id, principal_id, source, issuer, seen_at)
				VALUES ($1, $2, $3, $4, now())`, lettings, principalID, row[0], row[1])
			if err != nil {
				t.Fatal(err)
			}
		}

		replace(t, "housing-officers")

		want := []string{
			observed("housing-officers"),
			"lettings declared ",
			"lettings observed https://auth.northwind.test/realms/other",
			"lettings seeded ",
		}
		if got := memberships(t); !slices.Equal(got, want) {
			t.Errorf("got %q\nwant %q", got, want)
		}
	})
}

func TestEnsureConnect(t *testing.T) {
	t.Run("missing, then present", func(t *testing.T) {
		d := dbtest.New(t)
		d.Seed(t)
		pool := d.PoolAs(t, "auro_registry")

		first, err := registry.EnsureConnect(t.Context(), pool)
		if err != nil {
			t.Fatal(err)
		}
		var kind, source, status string
		var name *string
		err = d.Pool.QueryRow(t.Context(), `
			SELECT type::text, source::text, status, display_name FROM registry.principal
			WHERE id = $1 AND key = 'connect'`, first).Scan(&kind, &source, &status, &name)
		if err != nil {
			t.Fatal(err)
		}
		if kind != "app" || source != "seeded" || status != "active" || name == nil || *name != "Auro Connect" {
			t.Errorf("the connect principal is %s %s %s %v", kind, source, status, name)
		}

		again, err := registry.EnsureConnect(t.Context(), pool)
		if err != nil || again != first {
			t.Errorf("the second start gave %v, %v, want %v", again, err, first)
		}
		if n := count(t, d, `SELECT count(*) FROM registry.principal WHERE key = 'connect'`); n != 1 {
			t.Errorf("%d connect principals, want 1", n)
		}
	})

	for _, c := range []struct{ name, kind, status string }{
		{"retired", "app", "retired"},
		{"not an app", "person", "active"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := dbtest.New(t)
			id := uuid.Must(uuid.NewV7())
			_, err := d.Pool.Exec(t.Context(), `
				INSERT INTO registry.principal (id, type, key, display_name, source, status, created_at, updated_at)
				VALUES ($1, $2, 'connect', 'Auro Connect', 'seeded', $3, now(), now())`, id, c.kind, c.status)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := registry.EnsureConnect(t.Context(), d.PoolAs(t, "auro_registry")); !errors.Is(err, registry.ErrConnectUnusable) {
				t.Errorf("got %v, want ErrConnectUnusable", err)
			}
			var kind, status string
			if err := d.Pool.QueryRow(t.Context(), `SELECT type::text, status FROM registry.principal WHERE id = $1`, id).Scan(&kind, &status); err != nil {
				t.Fatal(err)
			}
			if kind != c.kind || status != c.status {
				t.Errorf("the principal became %s %s, want it left %s %s", kind, status, c.kind, c.status)
			}
		})
	}
}

func TestEnsureTeamsBot(t *testing.T) {
	t.Run("missing, then present", func(t *testing.T) {
		d := dbtest.New(t)
		d.Seed(t)
		pool := d.PoolAs(t, "auro_registry")

		first, err := registry.EnsureTeamsBot(t.Context(), pool)
		if err != nil {
			t.Fatal(err)
		}
		var kind, source, status string
		err = d.Pool.QueryRow(t.Context(), `
			SELECT type::text, source::text, status FROM registry.principal WHERE id = $1 AND key = 'teams-bot'`, first).
			Scan(&kind, &source, &status)
		if err != nil {
			t.Fatal(err)
		}
		if kind != "app" || source != "seeded" || status != "active" {
			t.Errorf("the teams-bot principal is %s %s %s, want an active, seeded app", kind, source, status)
		}
		again, err := registry.EnsureTeamsBot(t.Context(), pool)
		if err != nil || again != first {
			t.Errorf("the second start gave %v, %v, want %v", again, err, first)
		}
		if n := count(t, d, `SELECT count(*) FROM registry.principal WHERE key = 'teams-bot'`); n != 1 {
			t.Errorf("%d teams-bot principals, want 1", n)
		}
	})

	t.Run("retired", func(t *testing.T) {
		d := dbtest.New(t)
		_, err := d.Pool.Exec(t.Context(), `
			INSERT INTO registry.principal (id, type, key, display_name, source, status, created_at, updated_at)
			VALUES ($1, 'app', 'teams-bot', 'Auro Teams bot', 'seeded', 'retired', now(), now())`, uuid.Must(uuid.NewV7()))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := registry.EnsureTeamsBot(t.Context(), d.PoolAs(t, "auro_registry")); !errors.Is(err, registry.ErrTeamsBotUnusable) {
			t.Errorf("got %v, want ErrTeamsBotUnusable", err)
		}
	})
}

func TestConnectActive(t *testing.T) {
	d := dbtest.New(t)
	d.Seed(t)
	pool := d.PoolAs(t, "auro_registry")
	connect, err := registry.EnsureConnect(t.Context(), pool)
	if err != nil {
		t.Fatal(err)
	}
	check := func(id uuid.UUID) error {
		return pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error { return registry.ConnectActive(t.Context(), tx, id) })
	}
	if err := check(connect); err != nil {
		t.Errorf("the active connect principal answered %v, want nil", err)
	}
	maya := uuid.MustParse("5eed0100-0000-4000-8000-000000000001") // seeded, active, but a person
	for name, id := range map[string]uuid.UUID{"no token's nil UUID": uuid.Nil, "another principal": maya, "an unknown id": uuid.Must(uuid.NewV7())} {
		if err := check(id); !errors.Is(err, registry.ErrConnectUnusable) {
			t.Errorf("%s answered %v, want ErrConnectUnusable", name, err)
		}
	}
	if _, err := d.Pool.Exec(t.Context(), `UPDATE registry.principal SET status = 'retired' WHERE id = $1`, connect); err != nil {
		t.Fatal(err)
	}
	if err := check(connect); !errors.Is(err, registry.ErrConnectUnusable) {
		t.Errorf("the retired connect principal answered %v, want ErrConnectUnusable", err)
	}
}
