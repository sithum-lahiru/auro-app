## ADDED Requirements

### Requirement: Sign-in admits only a person

Sign-in SHALL refuse an issuer and subject whose principal is active and isn't a `person`, before any session is written. The callback SHALL answer 400 with the one failure page, set no session cookie, leave the identity's `last_seen_at` unchanged, and log `auth.refused` with reason `not_a_person`. A retired principal of any type SHALL still be refused as `retired`.

#### Scenario: an agent

- **WHEN** the Northwind seed is loaded under the issuer's URL, and the intake agent's subject, `intake-agent`, whose seeded identity under that issuer belongs to an active `agent`, signs in
- **THEN** the callback answers 400 with the one failure page, sets no session cookie, adds no `auth.session` row, leaves that identity's `last_seen_at` unchanged, and logs `auth.refused` with `reason` `not_a_person`

#### Scenario: a vendor agent

- **WHEN** the Northwind seed is loaded under the issuer's URL, and the Applicant helper's subject, `applicant-helper`, whose seeded identity under that issuer belongs to an active `vendor_agent`, signs in
- **THEN** the callback is refused the same way, with `reason` `not_a_person`

#### Scenario: an app

- **WHEN** the test adds an active `app` principal with an `oidc` identity under the issuer, and that subject signs in
- **THEN** the callback is refused the same way, with `reason` `not_a_person`

#### Scenario: a retired agent

- **WHEN** the intake agent is retired, and a subject whose identity belongs to it signs in
- **THEN** the callback answers 400, adds no `auth.session` row, and logs `auth.refused` with `reason` `retired`

#### Scenario: no groups written

- **WHEN** a subject whose identity belongs to the intake agent signs in with a groups claim holding a value `registry.group_mapping` maps
- **THEN** `registry.group_member` has no row for the intake agent that it didn't have before

#### Scenario: a person is unchanged

- **WHEN** `maya.chen`'s subject signs in after the intake agent's subject was refused
- **THEN** the sign-in succeeds, and the session points at Maya Chen's seeded principal

#### Scenario: the registry's error (unit test)

- **WHEN** `EnsurePrincipal` is called for an identity whose principal is an active `agent`, `vendor_agent` or `app`
- **THEN** it returns `ErrNotAPerson`, and no row in `registry.principal` or `registry.principal_identity` changes
