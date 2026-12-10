# ADR-035: Identity for Agents

## Status

Accepted

## Date

2026-12-03

## Context

The pack's ADR 16 says every agent has its own identity, in Entra or Keycloak, that a delegated call carries the agent and the person, and that vendor agents are mapped by their Microsoft IDs. It was due by 30 Nov. Against credential theft by agents, the pack's architecture lists "token exchange; agents never hold raw system credentials; short-lived tokens".

Most of the rule is already built:

- **The engine** decides as the agent and as the person acted for, and the stricter answer wins (AURO-89 decision 2).
- **The gateway** takes the person only from a person's token: the delegation claim, a person claim and no `idtyp` of `app` (AURO-8 decision 4).
- **Vendor agents** with no person are refused by `vendor-agents-act-for-a-person`.

No decision said what an agent's identity is, or how it comes to act for a person. AURO-4's threat model holds TM-GW-3, a stolen agent credential, open until one does. AURO-20's plan has the detail.

## Decision

1. **An agent is a registered principal,** an `agent` or a `vendor_agent`. Its identity is the client its IdP issues tokens to, named by the deployment's agent claim: `azp` on Keycloak and on Entra. Auro issues no agent credential and no token. A client that isn't registered is `unknown_principal`.
2. **An agent acts for a person only with a delegated token** that the client's IdP issued to it for that person. There are two ways to get one:
   - The person signs in to the agent, with the authorisation code grant, or with the device grant for an agent that has no browser of its own.
   - The IdP exchanges a token the person gave the agent, with Entra's on-behalf-of flow or RFC 8693 token exchange.

   The gateway sees the same claims either way. Auro neither mints nor exchanges tokens.

   The device grant can be phished: whoever enters a user code gives the token to whoever started the flow, on any machine. So it fits only where the IdP authenticates the client that starts it, as Keycloak does for a confidential client. On Entra, where it needs public client flows and security defaults block it, an agent acting for a person uses a browser sign-in or on-behalf-of, and tenants should block the device code.
3. **Only the token names the person on the gateway,** as ADR-031 says for every way in. On the hook and in Connect, only the vendor's authenticated record does. A header, a body field, an MCP `_meta` value or a tool's argument never names the person (TM-GW-2, TM-HK-2).
4. **Both are decided, and the stricter answer wins** (ADR-031, AURO-89 decision 2). A rule never grants an agent a person's rights. `context.delegated` only narrows a rule to calls made through an agent.
5. **The person must be registered as a person.** An agent can't act for an app, another agent or an unknown subject.
6. **An agent may act alone** with its own credential, through client credentials, and it gets only what rules grant it. A vendor agent may not act alone (`vendor-agents-act-for-a-person`).
7. **On a client's deployment, an agent's credential is a certificate or a federated credential, never a secret.** A secret is allowed only on Type B's own Keycloak, on a laptop or DAE, which hold no client's data. Tokens are the IdP's short-lived access tokens: 5 minutes by Keycloak's realm default, which ours keeps, and 60 to 90 minutes by Entra's. Auro never extends them.
8. **Vendor agents are mapped by the vendor's IDs,** as the registry already does for the Applicant helper and Microsoft 365 Copilot.
9. **Entra Agent ID,** Microsoft's own identity type for agents, fits point 1 if its tokens name the agent in the agent claim. Nothing is built for it.

## Rationale

- **The client's IdP already does this well.** It signs people in under the client's own MFA and Conditional Access, and it keeps the audit trail. Auro stays a relying party (ADR-012), with no signing key or credential store of its own to steal.
- **Only authentication names the person.** Anything an agent writes can be steered by content it reads. An agent that could name the person could pick one with more rights, or one who never asked.
- **The stricter answer.** The agent's limits and the person's limits both hold, so neither lends the other its rights.
- **Either way to a delegated token.** Agents differ: some have a front end the person already signed in to, and some have only a command line. Naming one grant would rule some of them out, and the gateway can't tell the tokens apart anyway.
- **No secrets on a client's deployment.** A secret can be copied and used from anywhere. A certificate's private key, or a federated credential, stays where the agent runs, as ADR-013 has for Auro's own apps.
- **Short-lived tokens.** A stolen token is good for minutes on Keycloak and about an hour on Entra. A stolen agent credential gets only that agent's own rights, never a person's (TM-GW-3).

## Consequences

- AURO-20 has the Northwind intake agent act for a person, through the device grant on Keycloak and a browser sign-in on Entra, and proves points 3 to 5 end to end through the gateway.
- On Entra, a browser sign-in needs no public client flows on the agent's app. Left off, they keep the device code and the password grant away from it, which security defaults alone don't: on the demo tenant they block the device code but let the password grant through (AURO-20's task 0.2).
- Auro can't tell a token from a phished sign-in from a genuine one, because both carry the same claims. The defence is the IdP's, as point 2 says, and AURO-20 adds the threat to AURO-4's threat model. Points 4 and 7 still bound what such a token can do.
- On Entra, a browser sign-in doesn't prove which agent asked for it. It's a public client: everything it sends is public or made by the program itself, so any program on the person's machine that knows the tenant and the agent's client ID gets the same token, which the gateway records as that agent acting for the person. Entra's `azpacr` can't tell them apart, because the agent's own sign-in is public too. Point 4 still bounds what such a program can do, but the decision log can name the wrong software. Proving the agent needs it to redeem the sign-in with its own certificate, or on-behalf-of.
- Six things are left open:
  - **The person's own group claims** when an agent acts for them: AURO-235. Until then, the person is decided with the registry's groups.
  - **Console sign-in refusing an identity registered to an agent:** AURO-236.
  - **A gateway check on a token's lifetime:** AURO-237. Until then, the IdP's lifetime is the only limit.
  - **Authenticating the Authorizer's gRPC callers:** AURO-121 (TM-AZ-1).
  - **How an agent gets its approval token** (TM-RG-11). ADR-032 has a retry name its approval by ID, and leaves a secret token until a channel can carry one.
  - **Proving the agent on Entra when it acts for a person:** AURO-256. Until then, an agent acting for a person on Entra is the one the token claims, not one it proved.

## Alternatives Considered

- **Auro mints or exchanges tokens itself,** as a token service in front of the gateway: rejected. Auro would hold signing keys, become an IdP to defend, and sit outside the client's MFA, Conditional Access and audit.
- **The agent names the person, in a header or in `_meta`, and Auro trusts the agent:** rejected, because anything the agent writes can be steered.
- **The password grant:** rejected. It's deprecated, and it puts a person's password through the agent.
- **Token exchange as the only way,** as the D-003 backlog item words it: rejected. An agent with no front end has no token from the person to exchange, and its own sign-in gives the gateway the same claims.
