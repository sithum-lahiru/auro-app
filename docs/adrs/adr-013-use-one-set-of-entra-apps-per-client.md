# ADR-013: Use One Set of Entra Apps per Client

## Status

Accepted

## Date

2026-10-30

## Decision

Each client's tenant gets its own set of single-tenant Entra apps.

| App | Purpose | Credential |
|---|---|---|
| Auro Connect | Graph and Management API reads | Federated credential from AKS, or a certificate on a VM |
| Auro console | Sign-in, with app roles | Federated client assertion, no secret |
| Copilot Studio hook | Lets Copilot Studio get a token for the hook | Microsoft-defined federated credential |
| Teams bot | Azure Bot identity | Single-tenant, or a user-assigned managed identity |
| Auro gateway | The audience of agents' tokens, and who may get one | None, it only receives tokens |

The console app has one exception: the laptop sign-in test ADR-012 asks for. A laptop has no federated token, so the test tenant's console app gets a time-boxed secret for that test only, removed afterwards. No deployed console uses a secret. That test ran on Fri 6 Nov 2026, and its secret has been deleted.

We ship the registrations as code with a documented admin-consent step, and we keep the app instance property lock on.

## Overrides

- Pack ADR 06: one Entra app per client becomes one set of apps per client.

## Rationale

The hook forces a single-tenant app, and many tenants block multi-tenant apps. A central Type B app would also hit the cap of 20 federated credentials at about 20 clients. Splitting the apps means a stolen bot credential can't read Copilot prompts.

## Consequences

- Each client's admin consents to several apps.
- Setup has more steps, so it has to be scripted. The test tenant's Auro Connect and Auro console apps were made by hand in the portal, and the script doesn't exist yet. [deploy/entra](../../deploy/entra/README.md) is the spec it follows: each app's permissions, roles and redirect URIs, including what the portal won't set.
- Each app has only the permissions it needs.
- The pack and the product owner's table say one app, so the product owner needs to hear about this change.

## Alternatives Considered

- One multi-tenant Type B app: rejected for the reasons above.
