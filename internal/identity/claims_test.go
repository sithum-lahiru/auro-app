package identity

import (
	"reflect"
	"testing"
)

// The fixtures are each issuer's claims as it sends them, all fictional.
func TestClaims(t *testing.T) {
	keycloak := claimNames{Subject: "sub", Name: "name", Roles: "roles", Groups: "roles"}
	authentik := claimNames{Subject: "sub", Name: "name", Roles: "groups", Groups: "groups"}
	entra := claimNames{Subject: "oid", Name: "name", Roles: "roles", Groups: "groups"}
	hinted := claimNames{Subject: "oid", LogoutHint: "login_hint"}
	const issuer = "https://auth.northwind.test/realms/auro"

	for _, c := range []struct {
		name  string
		names claimNames
		raw   map[string]any
		want  Claims
	}{
		{
			name:  "Keycloak, with groups from roles",
			names: keycloak,
			raw:   map[string]any{"sub": "a0000000-0000-4000-8000-000000000001", "name": "Maya Chen", "roles": []any{"admin", "offline_access"}},
			want: Claims{Issuer: issuer, Subject: "a0000000-0000-4000-8000-000000000001", Name: "Maya Chen", HasName: true,
				Roles: []string{"admin"}, Groups: []string{"admin", "offline_access"}, HasGroups: true},
		},
		{
			name:  "Authentik, with roles among the groups",
			names: authentik,
			raw:   map[string]any{"sub": "northwind-authentik-7f3a", "name": "Jordan Blake", "groups": []any{"approver", "Northwind Finance"}},
			want: Claims{Issuer: issuer, Subject: "northwind-authentik-7f3a", Name: "Jordan Blake", HasName: true,
				Roles: []string{"approver"}, Groups: []string{"approver", "Northwind Finance"}, HasGroups: true},
		},
		{
			name:  "Entra, whose person is oid and not sub",
			names: entra,
			raw: map[string]any{"sub": "pairwise-northwind-91c2", "oid": "00000000-0000-4000-8000-0000000000b3", "name": "Priya Nair",
				"roles": []any{"auditor", "Auro.Viewer"}, "groups": []any{"00000000-0000-4000-8000-0000000000c1"}},
			want: Claims{Issuer: issuer, Subject: "00000000-0000-4000-8000-0000000000b3", Name: "Priya Nair", HasName: true,
				Roles: []string{"auditor"}, Groups: []string{"00000000-0000-4000-8000-0000000000c1"}, HasGroups: true},
		},
		{
			name:  "Entra over the group limit, with no groups claim",
			names: entra,
			raw: map[string]any{"oid": "00000000-0000-4000-8000-0000000000b3", "roles": []any{"auditor"},
				"_claim_names": map[string]any{"groups": "src1"}},
			want: Claims{Issuer: issuer, Subject: "00000000-0000-4000-8000-0000000000b3", Roles: []string{"auditor"}},
		},
		{
			name:  "an empty groups claim, which removes memberships",
			names: entra,
			raw:   map[string]any{"oid": "northwind-oid-1", "groups": []any{}},
			want:  Claims{Issuer: issuer, Subject: "northwind-oid-1", HasGroups: true},
		},
		{
			name:  "a malformed groups claim, which changes nothing",
			names: entra,
			raw:   map[string]any{"oid": "northwind-oid-1", "groups": map[string]any{"value": "admin"}},
			want:  Claims{Issuer: issuer, Subject: "northwind-oid-1"},
		},
		{
			name:  "one role as a string",
			names: keycloak,
			raw:   map[string]any{"sub": "northwind-sub-1", "roles": "admin"},
			want:  Claims{Issuer: issuer, Subject: "northwind-sub-1", Roles: []string{"admin"}, Groups: []string{"admin"}, HasGroups: true},
		},
		{
			name:  "repeated and unknown roles",
			names: keycloak,
			raw:   map[string]any{"sub": "northwind-sub-1", "roles": []any{"admin", "superuser", "admin", 7}},
			want: Claims{Issuer: issuer, Subject: "northwind-sub-1", Roles: []string{"admin"},
				Groups: []string{"admin", "superuser", "admin"}, HasGroups: true},
		},
		{
			name:  "no name, or an empty one",
			names: keycloak,
			raw:   map[string]any{"sub": "northwind-sub-1", "name": ""},
			want:  Claims{Issuer: issuer, Subject: "northwind-sub-1"},
		},
		{
			name:  "a logout hint",
			names: hinted,
			raw:   map[string]any{"oid": "northwind-oid-1", "login_hint": "northwind-hint-0001"},
			want:  Claims{Issuer: issuer, Subject: "northwind-oid-1", LogoutHint: "northwind-hint-0001"},
		},
		{
			name:  "a logout hint that isn't a string",
			names: hinted,
			raw:   map[string]any{"oid": "northwind-oid-1", "login_hint": []any{"northwind-hint-0001"}},
			want:  Claims{Issuer: issuer, Subject: "northwind-oid-1"},
		},
		{
			name:  "no logout hint claim",
			names: hinted,
			raw:   map[string]any{"oid": "northwind-oid-1"},
			want:  Claims{Issuer: issuer, Subject: "northwind-oid-1"},
		},
		{
			name:  "a logout hint the issuer doesn't name",
			names: entra,
			raw:   map[string]any{"oid": "northwind-oid-1", "login_hint": "northwind-hint-0001"},
			want:  Claims{Issuer: issuer, Subject: "northwind-oid-1"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := c.names.claims(issuer, c.raw)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("got  %+v\nwant %+v", got, c.want)
			}
		})
	}

	t.Run("no subject", func(t *testing.T) {
		for _, raw := range []map[string]any{
			{"sub": "pairwise-northwind-91c2"}, // Entra reads oid, not sub
			{"oid": ""},
			{"oid": 42},
		} {
			if _, err := entra.claims(issuer, raw); err == nil {
				t.Errorf("%v mapped with no subject", raw)
			}
		}
	})
}
