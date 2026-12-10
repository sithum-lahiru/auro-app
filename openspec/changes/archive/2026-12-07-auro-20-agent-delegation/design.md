# Design: AURO-20 an agent never gets more than the person it acts for

## Context

What's in place, and this change leaves it as it is:

- **The engine.** `policy.Evaluate` (`internal/policy/evaluate.go`) checks that the actor and the person acted for are both registered. It then runs routes, the deciding set and the gates as each of them, and the stricter side wins: deny, then pending, then allow, with the actor's rule on a tie. Cedar's context carries `delegated`, so a pack can say a rule applies only through an agent. Northwind's `people-call-case-tools-through-an-agent` is one.
- **The gateway.** The model listener's `extAuthz` and the MCP listener's processor build `auro_obo_issuer` and `auro_obo_subject` from the token alone, under one condition: the delegation claim, a non-empty person claim, and no `idtyp` of `app` (AURO-8 decision 4, AURO-114). `internal/extauthz` turns them into `policy.Request.OnBehalfOf`. One empty value without the other is refused by `Validate`.
- **Resolve.** It maps the person to a principal registered as a `person`, or denies `unknown_principal` with "The person acted for isn't registered". It maps only the actor's group claims (`resolve.go`), so a person acted for is decided with the registry's groups.
- **The record.** `decisions.decision` keeps `actor_id` and `on_behalf_of_id`, and each match records whether it matched as the person.
- **The intake agent.** `python/intake-agent` gets a client-credentials token, from Keycloak with its secret or from Entra with its certificate (AURO-150). It always acts alone.
- **The realms.** The `intake-agent` Keycloak client allows client credentials and nothing else. Keycloak's users `maya.chen`, `jordan.blake` and `priya.nair` have the subjects the seed gives them, `a0000000-…-0001` to `-0003`, and test passwords. The local stack imports `auro-realm.json` on every start.
- **The demo tenant.** The Applicant helper's connector app gets a delegated `Gateway.CallForUser` token for Maya. The intake agent app holds `Gateway.Call` as an app role, with a certificate that expires on 7 Dec (`deploy/entra/README.md`).

The pack's ADR 16 says: "Every agent has its own identity (Entra app/agent ID or Keycloak); delegated calls carry agent + person; vendor agents mapped by their Microsoft IDs". The pack's architecture lists "token exchange; agents never hold raw system credentials; short-lived tokens" against credential theft by agents.

## Goals / Non-Goals

**Goals:**

- Write down, as ADR-035, what an agent's identity is and how it acts for a person.
- Prove end to end, with real tokens through the gateway, that an agent never gets more than its person, and that only the token names the person.
- Let the intake agent act for a person on a laptop and on UAT, so delegation can be shown with our own client.

**Non-Goals:** as `proposal.md` lists them. In short: no change to the gateway, the Authorizer or the evaluator; the person's own group claims, console sign-in by an agent identity, gRPC caller authentication, approval token delivery and Entra Agent ID all wait.

## Decisions

### 1. ADR-035, "Identity for Agents"

It answers the pack's ADR 16, and the `docs/adrs/README.md` row for it changes from "Later, by 30 Nov" to ADR-035. It decides:

1. **An agent is a registered principal**, an `agent` or a `vendor_agent`, whose identity is the client its IdP issues tokens to: the deployment's agent claim, `azp` on Keycloak and Entra. Auro issues no agent credential and no token. An unregistered client is `unknown_principal`.
2. **An agent acts for a person only with a delegated token.** The client's IdP issues it to the agent for that person, in one of two ways:
   - The person signs in to the agent: the authorisation code grant, or the device grant for an agent with no browser of its own.
   - The IdP exchanges a token the person gave the agent: Entra's on-behalf-of flow, or RFC 8693 token exchange.

   The gateway sees the same claims either way. Auro neither mints nor exchanges tokens.

   The device grant can be phished: whoever enters a user code gives the token to whoever started the flow, on any machine. So it fits only where the IdP authenticates the client that starts it, as Keycloak does for a confidential client. On Entra, where it needs public client flows and security defaults block it, an agent acting for a person uses a browser sign-in or on-behalf-of, and tenants should block the device code.
3. **Only the token names the person** on the gateway. On the hook and in Connect, only the vendor's authenticated record does. A header, a body field, an MCP `_meta` value or a tool's argument never names the person (TM-GW-2, TM-HK-2).
4. **Both are decided, and the stricter answer wins** (ADR-031, AURO-89 decision 2). A rule never grants an agent a person's rights. `context.delegated` only narrows a rule to calls through an agent.
5. **The person must be registered as a person.** An agent can't act for an app, another agent or an unknown subject.
6. **An agent may act alone** with its own credential, client credentials, and gets only what rules grant it. A vendor agent may not act alone (`vendor-agents-act-for-a-person`).
7. **Agents' credentials on a client's deployment are certificates or federated credentials, never secrets.** A secret is allowed only on Type B's own Keycloak, on a laptop or DAE, which hold no client's data. Tokens are the IdP's short-lived access tokens: 5 minutes by Keycloak's realm default, which ours keeps, and 60 to 90 minutes by Entra's. Auro never extends them. A stolen agent credential gets only that agent's own rights, never a person's (TM-GW-3). Checking a token's lifetime at the gateway is left as a follow-up.
8. **Vendor agents are mapped by the vendor's ids,** as the registry already does for the Applicant helper and Microsoft 365 Copilot.
9. **Entra Agent ID** is Microsoft's own identity type for agents. Its tokens fit point 1 if they name the agent in the agent claim. This ADR builds nothing for it.
10. **Follow-ups it names**, five of them:
    - the person's own group claims when acted for
    - console sign-in refusing agent identities
    - a gateway check on a token's lifetime
    - authenticating the Authorizer's gRPC callers (AURO-121)
    - how an agent gets its approval token (TM-RG-11)

### 2. No new code on the request path

The gateway's expressions, `internal/extauthz`, `Resolve` and `Evaluate` stay as they are. What's missing is proof, not behaviour. If a locked scenario in `agent-delegation` fails against today's code, that's a bug in the request path, and a stop-and-amend.

### 3. The intake agent uses the device grant on Keycloak, and a browser sign-in on Entra

The intake agent is a command-line client with no front end of its own, so no token from the person ever reaches it to exchange. The person signs in to the agent itself, and the IdP issues the delegated token directly. That's ADR-035's first way.

On Keycloak it uses the device grant (RFC 8628). It needs no redirect URI or local listener, and the presenter can sign in on a second screen or a phone. Keycloak authenticates the intake agent with its secret before it issues a user code, so only someone holding that secret can start one.

On Entra it uses a browser sign-in: the authorization code grant with PKCE, through azure-identity's `InteractiveBrowserCredential`. The client listens on `http://localhost` on a free port, opens the system browser at Entra's sign-in page, and trades the code that comes back for the token. The person signs in on the machine the client runs on, and a sign-in started anywhere else can't deliver its code there. Task 0.2 found that the demo tenant's security defaults block the device code (`AADSTS530035`). Microsoft now blocks it by default, because it's easy to phish.

Each IdP gives a token whose `azp` is the intake agent and whose person claim is the person who signed in. On Keycloak the token also carries `sid`, and on Entra it carries `scp`.

Alternatives:

- **A browser sign-in on Keycloak too.** One flow everywhere, but it would redo group 1's realm change and its two locked tests, and AURO-8's locked "the realm files" requires `standardFlowEnabled` false. On Keycloak the device grant stays behind the client's secret, which only Type B holds.
- **The device code on Entra.** Security defaults block it, and it needs public client flows, which also let the password grant through. Task 0.2 got a password-grant token for Maya while they were on.
- **The password grant.** Refused: it's deprecated, and it would put a person's password through the agent. The realm keeps `directAccessGrantsEnabled` off.
- **RFC 8693 exchange on Keycloak.** It still needs a subject token from a sign-in first, so it only adds a step.

### 4. One agent identity, two grants

The `intake-agent` Keycloak client keeps client credentials and gains the device grant, through one client attribute, `oauth2.device.authorization.grant.enabled`. On Entra, the intake agent app gets a redirect URI, `http://localhost`, under Mobile and desktop applications, and the delegated `Gateway.CallForUser`, with admin consent. Public client flows stay off. It stays assigned to the gateway API app, and keeps no secret.

Entra decides whether a request comes from a public client by its redirect URI. A Mobile and desktop applications redirect makes the browser sign-in a public client's, with no secret. The device code, the password grant (ROPC) and integrated Windows authentication send no redirect URI, so with public client flows off, Entra treats them as a confidential client's and refuses them without a credential (`AADSTS7000218`). That's how the demo tenant is meant to refuse the password grant, as decision 3 requires, with no Conditional Access and no change to security defaults. Task 0.2 checks it, and task 3.1 records it.

`azp` is the intake agent either way, so the registry keeps one principal. Its rows read as the same agent acting alone or for someone.

A second client, such as `intake-agent-for-person`, was rejected. It would be a second agent in the registry and the seed, and the walkthrough's rows would name an agent nobody knows.

### 5. The client's settings

`AURO_ACT_FOR` unset or empty keeps today's behaviour. `person` turns on the sign-in for a person. Any other value is a setting error naming `AURO_ACT_FOR`, so a typo never quietly acts alone. The person is never named in a setting: whoever signs in is the person.

| Setting | Read when | Holds |
|---|---|---|
| `AURO_ACT_FOR` | always | unset, empty or `person` |
| `KEYCLOAK_DEVICE_URL` | Keycloak, for a person | the realm's device endpoint, `…/realms/auro/protocol/openid-connect/auth/device` |
| `KEYCLOAK_TOKEN_URL`, `KEYCLOAK_INTAKE_AGENT_SECRET` | Keycloak, either way | as today. The device grant also polls the token URL as the intake agent |
| `AURO_GATEWAY_PERSON_SCOPE` | Entra, for a person | `api://<Auro gateway's client ID>/Gateway.CallForUser` |
| `ENTRA_TENANT_ID`, `INTAKE_AGENT_CLIENT_ID` | Entra, either way | as today |
| `INTAKE_AGENT_CERTIFICATE`, `AURO_GATEWAY_SCOPE` | Entra, acting alone only | as today. Not read, so not required, when acting for a person |

The prompt goes to standard error. On Keycloak it's "To act for a person, sign in at `<verification URL>` with the code `<user code>`." On Entra it's "To act for a person, sign in in the browser window that just opened. This waits up to 2 minutes." The beat's result goes to standard output, as today. Nothing else from the sign-in is printed or logged. The token lives in memory for the one command, so each command asks for a sign-in. Keycloak's and Entra's browser sessions make each sign-in after the first a confirmation.

## Interfaces

### Contract

No `.proto` or TypeSpec change. `DecideRequest.on_behalf_of` and `PrincipalRef` already carry the person.

### Realm files: `config/keycloak/auro-realm.json` and `auro-realm.dae.json`

```diff
       "clientId": "intake-agent",
       …
       "serviceAccountsEnabled": true,
       "standardFlowEnabled": false,
       "implicitFlowEnabled": false,
       "directAccessGrantsEnabled": false,
+      "attributes": {
+        "oauth2.device.authorization.grant.enabled": "true"
+      },
```

The realm keeps Keycloak's defaults for the device code's lifespan, 600 seconds, and its polling interval, 5 seconds.

### Intake agent: `settings.py`

```diff
 @dataclass(frozen=True)
 class Keycloak:
     token_url: str
     secret: str = field(repr=False)
+    device_url: str | None = None  # KEYCLOAK_DEVICE_URL, set only when acting for a person

 @dataclass(frozen=True)
 class Entra:
     tenant_id: str = field(repr=False)
     client_id: str = field(repr=False)
-    certificate: Path = field(repr=False)
-    scope: str = field(repr=False)
+    certificate: Path | None = field(repr=False)  # None when acting for a person
+    scope: str = field(repr=False)  # AURO_GATEWAY_SCOPE alone, AURO_GATEWAY_PERSON_SCOPE for a person

 @dataclass(frozen=True)
 class Settings:
     mcp_url: str
     source: Keycloak | Entra
+    for_person: bool = False  # AURO_ACT_FOR == "person"
```

### Intake agent: `tokens.py`

```diff
+Say = Callable[[str], None]  # writes one line to standard error
+
+class KeycloakPersonToken:
+    """The device grant as the intake-agent client, for whoever signs in (RFC 8628)."""
+    def __init__(self, settings: Keycloak, client: httpx.Client, say: Say,
+                 sleep: Callable[[float], None] = time.sleep,
+                 clock: Callable[[], float] = time.monotonic) -> None: ...
+    def token(self) -> str: ...
+
+class EntraPersonToken:
+    """azure-identity's InteractiveBrowserCredential for the intake agent app: a browser sign-in with PKCE, redirected to http://localhost."""
+    def __init__(self, settings: Entra, say: Say,
+                 credential: Callable[[str, str], Credential] = _browser) -> None: ...
+    def token(self) -> str: ...

-def source(settings: Keycloak | Entra, client: httpx.Client) -> TokenSource:
+def source(settings: Settings, client: httpx.Client, say: Say) -> TokenSource:
```

`KeycloakPersonToken` posts `client_id` and `client_secret` to `device_url`, says the prompt, and polls `token_url` with `grant_type=urn:ietf:params:oauth:grant-type:device_code`. It waits `interval` seconds between polls, adds 5 on `slow_down`, and stops at `expires_in`. `access_denied`, `expired_token`, a timeout and any other error each raise `TokenError("The sign-in for a person didn't finish.")`, which `cli.run` already turns into exit 2.

`EntraPersonToken` says the prompt, then asks the credential once for `AURO_GATEWAY_PERSON_SCOPE`. `_browser` builds the credential with `timeout=120`, because azure-identity can't see a closed window: it waits for the redirect until the timeout, 300 seconds by default, which looks like a freeze on stage. Any failure, such as no browser to open or no sign-in within 2 minutes, raises the same `TokenError`.

## Data changes

None. No migration, seed change or new column. The locked suite applies its own test pack to its own database. Northwind's packs and seed stay as they are.

## Test strategy

**Locked**, written by Sabesan with `/tests-from-plan` in `tests/acceptance/auro-20-agent-delegation`:

- Every scenario in `agent-delegation`.
- `gateway-auth`'s "the device grant" and "a real device authorization".

`gateway-auth`'s other scenarios stay locked in AURO-8's suite as they are. Its "the realm files" check doesn't read `attributes`, so it still passes, and the new suite covers the attribute.

"A real device authorization" runs against the pinned Keycloak image, importing `auro-realm.json` with the test's secret, as AURO-8's "a real token" does. The end-to-end stack below has no Keycloak, because its tokens come from the key server. So the suite starts both: AURO-114's stack for `agent-delegation`, and a Keycloak for that scenario.

Definitions the locked scenarios use:

- **The end-to-end stack** is AURO-114's shape, under the laptop's claim map `azp`, `sub` and `sid`. It runs:
  - Postgres with the migrations, the Northwind seed and the delegation test pack.
  - The Authorizer.
  - The pinned agentgateway with `config/agentgateway/config.yaml`, both listeners.
  - A key server that signs tokens and serves its keys as the issuer's.
  - A stub model upstream, and the stub case system.
- **A valid token** is one the stack's key server signs, with `iss` the seed's issuer and `aud` `auro-gateway`, unexpired. Its `azp` is `intake-agent` unless the scenario names another. It has no `sid`.
- **A person's token for X** is a valid token that also carries `sid`, a random `northwind-session-` value, with `sub` the subject the seed gives X: `a0000000-0000-4000-8000-000000000001` for `maya.chen`, `…0002` for `jordan.blake`, `…0003` for `priya.nair`.
- **The delegation test pack** is one `custom` policy, `delegation-test`, inserted as registry rows with no scope: no `registry.policy_scope` row. The Authorizer reads the registry, so the pack doesn't depend on AURO-74's file layout, and a policy with no scope applies to every request, on both sides, before and after AURO-74. It holds two rules, and nothing in Northwind's packs or the seed changes:

  ```cedar
  @id("test-priya-no-model-x")
  @rule("Priya Nair may not call Model X.")
  forbid (principal == person::"priya.nair", action == Action::"invoke", resource == model::"model-x");

  @id("test-priya-no-search")
  @rule("Priya Nair may not search the case system.")
  forbid (principal == person::"priya.nair", action == Action::"call", resource == tool::"case-system.search-cases");
  ```

  Each rule refuses Priya only as herself, so a refusal can come only from the person's side of the call.
- **The say-hello request** is AURO-8's: `POST /v1/chat/completions` for the named model with one user message, "Say hello".

**Unit tests**, by the developer: every `intake-agent-client` scenario marked "(unit test)", with fake Keycloak and Entra. They give `KeycloakPersonToken` a fake `sleep` and `clock`, so the waits those scenarios name are checked as asked for, and take no real time.

**Walkthroughs**, by a person:

- `intake-agent-client`'s laptop and UAT runs for Maya.
- `gateway-auth`'s "a person's token from the device grant".
- Task 0.2's spike.

## Non-functional requirements

- **Performance:** nothing on the request path changes. A sign-in for a person comes before a command, measured in human seconds, outside the gateway.
- **Security:**
  - A new grant on the intake agent's Keycloak client, on laptops and DAE. The device grant can be phished, but Keycloak authenticates the client before it issues a user code, so an attacker needs the client's secret first. DAE's Keycloak is public, and holds only Northwind's fictional people.
  - On Entra, the intake agent app gains a `http://localhost` redirect and a delegated permission. Public client flows stay off, so neither the device code nor the password grant reaches it. A browser sign-in delivers its code only to the machine where the person signed in, and PKCE binds it to the client that started the sign-in.
  - The gateway API app requires assignment, so only assigned people get a token for it, and a delegated token carries only that person's rights.
  - Nothing Auro trusts changes: the gateway still takes the person only from the token.
- **Privacy:** no new personal information is stored. The decision row already records the person. The client never prints or logs the person's subject, name or token, and its canary tests check that.
- **Accessibility:** N/A. The sign-in prompt is a plain line of text, and the sign-in page is the IdP's.

## Rollout and rollback

- **Laptops:** Keycloak imports the realm on every start, so `make down` then `make up` picks up the attribute. Nothing else changes for anyone who doesn't set `AURO_ACT_FOR`.
- **DAE:** its Keycloak imports `auro-realm.dae.json` only on its first start, so the file alone never reaches it. The grant is turned on by hand in Keycloak's admin console (task 3.5), following a new `docs/DEPLOYMENT.md` section (task 1.3), as AURO-8 added the `intake-agent` client. The file keeps a rebuilt DAE the same.
- **UAT:** by hand on the demo tenant (task 3.1), recorded in `deploy/entra/README.md`. Nothing in UAT's images or compose file changes.
- **Rollback:** revert the realm attribute, and restart Keycloak on a laptop. On DAE, also turn the grant off by hand in the admin console. On Entra, remove the `http://localhost` redirect and the delegated permission. The client with `AURO_ACT_FOR` unset is unaffected either way.

## Observability

No new log events or metrics. Each decided call's row names the agent and the person, which the console's Audit trail already shows. The gateway's log lines still carry only `auro.issuer` and `auro.subject`, the agent.

## What breaks if this is wrong, and how we'd know within an hour

- **The engine or the gateway doesn't intersect as we believe.** The new locked suite goes red on its first CI run after task 0.1, before any code is written, because it tests behaviour that's already there.
- **A person's token lacks its deployment's delegation claim.** The call would be decided as the agent acting alone. Task 0.2's spike shows the claims before any code. Later, the laptop walkthrough's rows show no person.
- **The realm attribute is wrong.** Keycloak fails to import the realm, so `make up` hangs on Keycloak's health check. Or AURO-8's "a real token" and this change's "a real device authorization" go red on CI.
- **The client's acting-alone path breaks.** "Acting alone is unchanged" fails in `make check`. On a laptop, `search` exits 2 with a token error on its first run.
- **Entra refuses the browser sign-in on the intake agent app.** Task 0.2's second run, then the UAT walkthrough, fails at the sign-in with an `AADSTS` code.
- **The demo tenant gives the intake agent app a token for a password.** Task 0.2 posts a password-grant request for the app as Maya and expects `AADSTS7000218`. Its first run, on 3 Dec with public client flows on, got a token. If one comes back with them off, Piyal turns off whatever lets it through before task 3.1, or the plan amends.
- **DAE's Keycloak doesn't have the grant.** DAE's device endpoint refuses the intake agent with `unauthorized_client`. Task 3.5's check catches it.

Nothing on UAT's images or compose file changes. So a mistake can't take UAT down, and the worst case on the demo tenant is a refused sign-in for the intake agent app.

## Risks / Trade-offs

- **A Keycloak device-grant token might not carry `sid`,** which is the laptop's delegation claim. Then the gateway would treat the call as the agent acting alone. Task 0.2 checks it before any code.
- **Entra might refuse the browser sign-in on an app that also holds a certificate,** or might need the intake agent assigned differently. Task 0.2's second run checks it on the demo tenant.
- **Maya may be asked to register for MFA** on her first browser sign-in, because security defaults make every user register. Task 0.2's second run shows what she's asked. If she registers an authenticator then, the 8 Dec demo's sign-in as Maya may ask for MFA too, so Kasun agrees when the second run happens.
- **The browser sign-in needs a browser on the machine the client runs on.** The plan acts for a person only from a laptop. Over SSH, in a container or in CI, the client can only act alone.
- **The intake agent's certificate expires on 7 Dec.** Acting alone on UAT needs a new one, which is AURO-122's clean-up. Acting for a person doesn't need it.
- **A locked AURO-8 requirement changes** ("can use only client credentials"). AURO-8 is archived and Thahsan's, and its test still passes. The new suite locks the new attribute.
- **AURO-74 (PL-001, Sabesan's plan in review) scopes each policy per side** under delegation. A policy scoped to agents never runs against the person, and a person-scoped policy reaches an agent's call only on the person's side. That fits ADR-035's point 4. The delegation test pack's rules must reach persons, or the two `test-priya-…` rules never run. Sabesan, who writes AURO-74 and this change's locked tests, settled it in review: the pack is registry rows with no scope, which applies to every request on both sides, whichever plan lands first.
- **The person's own group claims are still ignored** when an agent acts for them. If the registry's groups are wider than the IdP's, an agent acting for that person is decided with the wider set. ADR-035 names this, and a follow-up ticket fixes it. No caller sends a person's group claims today.

## Stop-and-amend items for this plan

- Any change to the gateway's config, `internal/extauthz`, `Resolve` or `Evaluate`, including one a failing `agent-delegation` scenario seems to need.
- A new Python dependency, such as `msal`, if azure-identity's browser credential isn't enough.
- Any change to Northwind's packs or seed.
- A Keycloak realm-wide setting, a Keycloak version change, or a second client.

## I'm not sure about

Thahsan's, from the plan draft on 2 Dec:

- **The walkthrough shows no refusal because of the person.** Through an agent, Northwind's packs treat Maya, Jordan and Priya alike. So the walkthrough shows rows naming the person, but never a call refused because of who it's for, and only the locked suite's test pack shows that. A Northwind rule such as "auditors don't change cases" would show it to CMHC. But it changes Northwind's pack, which moves the console's rule counts and the locked tests that count them. That's a stop-and-amend here, or its own ticket.
- **Public client flows on the demo tenant's intake agent app.** Resolved on 3 Dec: task 0.2 found the tenant's security defaults block the device code and let the password grant through. Thahsan chose a browser sign-in on Entra, with public client flows off (decisions 3 and 4).
- **A sign-in rather than token exchange.** The backlog item says "token exchange". The plan has the person sign in to the agent, because the intake agent has no front end handing it a person's token, and ADR-035 records exchange as equally valid. That may not be what the item's author meant. If it has to be exchange, the intake agent needs a front end or a second hop, and the plan grows.
- **A sign-in per command.** The token lives only in memory, so `search`, `send`, `update` and `retry` each ask for one. The IdP's browser session makes the repeats quick, but a walkthrough has four prompts. A cache in the OS keychain would cut that, at the cost of a person's token at rest on the presenter's laptop.
