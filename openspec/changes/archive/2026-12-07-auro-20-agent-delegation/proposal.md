Tier: T2

# AURO-20: an agent never gets more than the person it acts for

Plane: AURO-20, "D-003 · Delegation: agent ∩ user". Author: Thahsan (`mthahzan`). Reviewer: Sabesan, who also writes the locked tests (ADR-008), as Sprint 2's team plan has it. CI's `approvals` job wants the tech lead's approval on a T2 change's `-Plan` PR when the final PR opens. The tech lead is this plan's author and can't approve it, so task 0.4 settles how that gate is met. AURO-220 (#518) is the gate change that does it.

Amended on 3 Dec (`AURO-20/thahsan/AgentDelegation-EntraSignIn-Plan`): on Entra the intake agent signs a person in through the browser, not the device code. Task 0.2 found the demo tenant's security defaults block the device code, and its public client flows let the password grant through.

## Why

The backlog asks for "token exchange so agents act on behalf of a user", and that an agent "can never exceed user permissions (tested)". Security review #1 checks this for the CMHC build on 18 Dec.

Most of the rule is already in place:

- **The engine.** With a person acted for, `Evaluate` decides as the agent and as the person, and the stricter answer wins (AURO-89 decision 2, `cedar-evaluator`'s "An agent never exceeds the person it acts for").
- **The gateway.** It takes the person only from a person's token: the delegation claim, a person claim and no `idtyp` of `app` (AURO-8 decision 4, `gateway-decisions`).
- **Vendor agents.** One with no person is refused by `vendor-agents-act-for-a-person`.

Three things are missing:

1. **No decision says what an agent's identity is.** The pack's ADR 16, "Identity for agents", was due by 30 Nov and has no ADR. AURO-4's threat model still lists TM-GW-3, a stolen agent credential, as Open, "waiting on the agent-identity ADR".
2. **The intersection is only proved inside the engine.** `cedar-evaluator`'s scenario runs on `Evaluate`. No end-to-end test shows a real token through the gateway refused because the person may not. Nor does any test show that a header or a body can't name a person. So TM-GW-2 and TM-AZ-8 stay Planned.
3. **Our own agent can't act for anyone.** The intake agent gets only client-credentials tokens, so it always acts alone. Only Copilot Studio's Applicant helper, on UAT, has ever acted for a person. Nobody can show delegation on a laptop, and no Auro-side client shows how an agent should get a person's token.

Who has it: security review #1, the CMHC build's "an agent can only do what its person can", and anyone building an agent against Auro.

Tier T2: it changes how agents sign people in, in both Keycloak realms and on the demo tenant's intake agent app. It also modifies a locked AURO-8 requirement, that the intake agent "can use only client credentials".

## What changes

- **ADR-035, "Identity for Agents"**, answers the pack's ADR 16. An agent is a registered principal named by its IdP client. It acts for a person only with a delegated token the client's IdP issued to it for that person, either after the person signs in to the agent or through the IdP's token exchange. The person comes only from that token, or from a vendor's authenticated record, never from a header, a body or a tool's arguments. Auro never issues or exchanges tokens itself. The device grant can be phished, so on Entra an agent acting for a person uses a browser sign-in or on-behalf-of.
- **Locked end-to-end proof through the gateway**, on the model route and the MCP route:
  - The agent is refused what the person may not do.
  - The person doesn't lend the agent their rights.
  - Headers and bodies can't name or swap the person.
  - An agent can't act for a person Auro doesn't know.
- **The intake agent can act for a person.** With `AURO_ACT_FOR=person`, it signs the person in, through the OAuth device grant (RFC 8628) on Keycloak or a browser sign-in on Entra, then runs its beat with that person's delegated token. Unset, it acts alone as today.
- **The intake-agent Keycloak client gains the device grant**, in both realm files, alongside client credentials. DAE gets it by hand, because it imports its realm only once. On the demo tenant, the intake agent app gets a `http://localhost` redirect and the delegated `Gateway.CallForUser`, still with no secret. Public client flows stay off, so the tenant refuses the device code and the password grant for it.

## Non-goals

- **No change to the gateway, the Authorizer or the evaluator.** If one turns out to be needed, that's a stop-and-amend.
- **The person's own group claims when an agent acts for them.** `Resolve` maps only the actor's group claims, so the person acted for is decided with the registry's groups. A follow-up ticket, named in ADR-035.
- **Console sign-in refusing an identity registered to an agent.** `EnsurePrincipal` doesn't check the principal's type. It's an unverified lead from 16 Nov, and task 0.3 files it as its own ticket.
- **Authenticating the Authorizer's gRPC callers.** That's TM-AZ-1, AURO-121.
- **How an agent gets its approval token** (TM-RG-11).
- **Entra Agent ID**, Microsoft's agent identity type. ADR-035 records how it would fit, and builds nothing for it.
- **A gateway check on a token's lifetime.** ADR-035 sets the rule, and the IdP enforces it.
- **The Copilot Studio hook's person** (TM-HK-2). That's HK-001, in Sprint 3.
- **Editing `docs/threat-model.md`.** It lives on AURO-4's branch. This change leaves AURO-4 a note of which rows move.

## Capabilities

### New Capabilities

- `agent-delegation`: what holds end to end when an agent acts for a person through the gateway. The person's own limits apply, the agent's own limits apply, only the token names the person, and the person must be registered.

### Modified Capabilities

- `intake-agent-client`: the client can act for a person who signs in to it, through the device grant on Keycloak or a browser sign-in on Entra, and keeps nothing identifying, including the person's token and the device code.
- `gateway-auth`: the intake agent's Keycloak client can use the device grant as well as client credentials.

## Impact

- **Docs:** a new `docs/adrs/adr-035-identity-for-agents.md`, and two rows in `docs/adrs/README.md`, one in the ADR list and the pack ADR 16 row. `deploy/entra/README.md` changes its intake agent section. `demo/northwind/WALKTHROUGH.md` gains the beats for a person. `docs/DEPLOYMENT.md` gains the by-hand step for DAE.
- **Config:** `config/keycloak/auro-realm.json` and `auro-realm.dae.json`, where the `intake-agent` client gains one attribute. Existing laptops need Keycloak's realm imported again. DAE gets the attribute by hand in Keycloak's admin console.
- **Python, demo client only:** `python/intake-agent`, in `settings.py`, `tokens.py`, `cli.py`, its README and tests. Three new settings: `AURO_ACT_FOR`, and `KEYCLOAK_DEVICE_URL` and `AURO_GATEWAY_PERSON_SCOPE`, which are read only when it's `person`. Acting for a person on Entra reads neither `INTAKE_AGENT_CERTIFICATE` nor `AURO_GATEWAY_SCOPE`. No new dependency: azure-identity already has a browser sign-in credential, and the Keycloak flow is two `httpx` calls.
- **Tests:** a new locked suite, `tests/acceptance/auro-20-agent-delegation`.
- **Demo tenant, by hand:** on the intake agent app, a `http://localhost` redirect and the delegated `Gateway.CallForUser` with admin consent, public client flows left off, and a check that the tenant refuses the password grant for it.
- **No change** to Go code, the contract, the schema, the gateway's config, the seed or the console.
