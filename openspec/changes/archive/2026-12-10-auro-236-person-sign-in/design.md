# Design: AURO-236 console sign-in admits only a person

## Context

`Service.Complete` verifies the ID token, then calls `Store.SignIn`. `Postgres.SignIn` runs one transaction: `registry.EnsurePrincipal`, then observed groups, then the session. `EnsurePrincipal` takes the subject's lock, then `TouchIdentity` sets `last_seen_at` and returns the principal's id, source and status. A retired one is `ErrRetired`, which `Complete` turns into the `retired` refusal. The type is never read.

## Interfaces

No TypeSpec or `.proto` change. The internal interfaces change as follows.

### Query: `internal/registry/queries.sql`

```diff
 -- name: TouchIdentity :one
 UPDATE registry.principal_identity i
 SET last_seen_at = now()
 FROM registry.principal p
 WHERE i.issuer = @issuer AND i.subject = @subject AND p.id = i.principal_id
-RETURNING i.id AS identity_id, p.id AS principal_id, p.source, p.status;
+RETURNING i.id AS identity_id, p.id AS principal_id, p.type, p.source, p.status;
```

### Go: `internal/registry`

```diff
-// declared names stay. It returns ErrRetired for a retired principal.
+// declared names stay. It returns ErrRetired for a retired principal, and
+// ErrNotAPerson for an active one that isn't a person.
 func EnsurePrincipal(ctx context.Context, tx pgx.Tx, c identity.Claims) (principalID, identityID uuid.UUID, err error) {
```

```diff
 // ErrRetired is what EnsurePrincipal returns for a retired principal.
 var ErrRetired = errors.New("registry: principal retired")
+
+// ErrNotAPerson is what EnsurePrincipal returns for an active principal that
+// isn't a person: an agent, a vendor agent or an app.
+var ErrNotAPerson = errors.New("registry: principal isn't a person")
```

```diff
 	case known.Status == "retired":
 		return uuid.Nil, uuid.Nil, ErrRetired
+	case known.Type != queries.VocabPrincipalTypePerson:
+		return uuid.Nil, uuid.Nil, ErrNotAPerson
 	}
```

### Go: `internal/auth`

```diff
 	// ErrRetired is what Store.SignIn returns for a retired principal.
 	ErrRetired = errors.New("auth: principal retired")
+	// ErrNotAPerson is what Store.SignIn returns for a principal that isn't a person.
+	ErrNotAPerson = errors.New("auth: principal isn't a person")
```

```diff
 	// SignIn resolves the claims to a principal and inserts the session, in one
-	// transaction. It returns ErrRetired for a retired principal.
+	// transaction. It returns ErrRetired for a retired principal, and
+	// ErrNotAPerson for an active one that isn't a person.
 	SignIn(ctx context.Context, c identity.Claims, s NewSession) (principalID uuid.UUID, err error)
```

```diff
 	ReasonRetired           = "retired"
+	ReasonNotAPerson        = "not_a_person"
 	ReasonDatabase          = "database"
```

`Postgres.SignIn` maps `registry.ErrNotAPerson` to `ErrNotAPerson`, and `Complete` maps that to `refuse(ReasonNotAPerson, err)`. `authtest.Store` gains `NotAPerson(subject string)`, beside `Retire`.

## Decisions

### 1. Refuse everything that isn't a person

The ticket names `agent` and `vendor_agent`. An `app` is no more a person than they are, and the console has no use for one: apps reach Auro with their own tokens, such as the Teams bot's `BotToken` and Connect's token, never through console sign-in, and none has an identity under the login issuer. Checking `type <> 'person'` is one rule, and a principal type added later is refused until someone decides otherwise, as ADR-035 point 5 does on the gateway. Settled in plan review.

### 2. In `EnsurePrincipal`, inside the transaction

The type comes back from the row `TouchIdentity` already locks and reads, so there's no second query, and the refusal rolls back `last_seen_at` with everything else. `EnsurePrincipal` has one caller, `Postgres.SignIn`, and its doc comment already says it resolves a person.

### 3. Retired first

A retired agent is refused as `retired`, as it is today. Only the reason in the log differs: an operator can't tell from it that the principal was an agent. Keeping it leaves AURO-71's locked scenarios and logs exactly as they are. Settled in plan review.

### 4. A reason of its own

`not_a_person` rather than reusing `retired`, so an operator reading `auth.refused` can tell a misconfigured IdP client from a retired person.

### 5. Defence in depth, and a misconfigured realm

An agent's identity is its client id, the `azp`, while console sign-in matches on `sub`. On Keycloak they can meet through a realm admin: a user's id is the ID token's `sub`, and an import can set it, as `config/keycloak/auro-realm.json` does for the seed's people. A user imported with the id `intake-agent` would sign in with the intake agent's registered subject. On Entra the console's subject is the person's object id and an agent's is its app's client id, which are different objects, so there's no way there. The check is defence in depth plus a guard against a misconfigured realm.

## Data changes

None.

## Test strategy

- **Locked tests** (AURO-289), Go against Postgres in `tests/acceptance/auro-236-person-sign-in/`, through the callback with AURO-71's fake issuer: each scenario in this change's `console-login` delta not marked `(unit test)`. The agent and vendor agent scenarios use the Northwind seed. "An app" is the one scenario with its own fixture: no seeded `app` has an identity, the Teams bot's and Connect's included, so the test adds an `app` principal with an `oidc` identity under the issuer itself.
- **Unit tests:** `EnsurePrincipal` returns `ErrNotAPerson` for each non-person type and touches nothing, and `Complete` maps the error to the reason.
- **Existing suites:** AURO-71's and AURO-134's locked suites still pass, unchanged.
- **No walkthrough.** Neither Keycloak nor Entra lets an agent's client complete a browser sign-in to the console's client in normal use, so a real IdP can't show this. The callback tests can.

## Non-functional requirements

- **Performance:** one more column on a row already read. No new query.
- **Security:** closes a way for a non-person to hold a console session. It fails closed: an unknown type is refused.
- **Privacy:** the log gains a fixed reason code and nothing else.
- **Accessibility:** N/A. The failure page is unchanged.

## Rollout and rollback

It ships with the registry binary. Rolling back the binary restores today's behaviour. There's no data to undo.

## Observability

`auth.refused` with `reason` `not_a_person`. Nothing else is logged, and the principal's id isn't, as for `retired`.

## What breaks if this is wrong, and how we'd know within an hour

- **The check refuses people.** If the type comparison is wrong, every console sign-in fails with the failure page. AURO-71's locked suite signs people in, so CI fails before the merge. On a deployment, the registry log shows `auth.refused` with `reason` `not_a_person` for every callback, and nobody can reach the console.
- **A person seeded or declared with the wrong type** can't sign in. The log shows `not_a_person` for that sign-in only, and the person reports it. The fix is the principal's row, not the code.
- **The check misses a non-person.** An agent's identity still gets a session. This change's locked scenarios fail in CI, and on a deployment `auth.signed_in` names a principal whose `registry.principal.type` isn't `person`.

## Risks

- **A person registered with the wrong type** can't sign in to the console after this. On `develop` that's seeded and declared principals, and the Northwind seed's people are all `person`. Decisions add principals too: `registry.ObservePrincipal` adds an unknown identity with whatever type its caller sends, from the decision log writer and Connect. The gateway's actor is always an `agent`, named by `azp`, so it reaches a person's console identity only through the subject collision in decision 5, or through a caller of the Authorizer naming it (AURO-121). That person is then refused. There's no supported way to change an observed principal's type, so the remedy is a data fix, not a row someone can edit.
- **AURO-211** adds `not_allowed` and `groups_unavailable` to the same reasons block in `internal/auth/auth.go`. Whoever lands on `develop` second keeps all three.

## Stop and amend, specific to this plan

- Any change to `Resolve` or the session query.
- Any change to the failure page or the callback's status codes.
- Refusing at a point other than `EnsurePrincipal`.

## I'm not sure about

Nothing open. Plan review settled three of the four questions: whether it can happen (decision 5), refusing apps (decision 1) and retired before type (decision 3). The fourth is a note for later:

- **`auro apply` (AURO-44).** Apply writes no `registry.principal` or `registry.principal_identity` row today (checked at `df8ffc27`). Whoever adds identity declarations to apply meets this rule then, and has to choose between refusing a declaration whose identity an observed person already holds, and re-pointing the identity, which refuses that person's next sign-in.
