# ADR-018: Adopt agentgateway, with a Fallback

## Status

Accepted

## Date

2026-10-30

## Decision

agentgateway is the single door for our own agents' model and MCP traffic. This answers pack ADR 07.

- We use it as configuration only, pinned by digest.
- It calls the Authorizer through `ext_authz` on every request, forwarding the request body so the Authorizer can read the model and tool.
- **Fallback:** if agentgateway blocks us, we use LiteLLM for model routes plus a thin Go MCP proxy.

The test on Thu 5 Nov, Chat Completions and the Responses API through its Azure provider, decides whether the fallback is needed.

## Rationale

The gateway is plumbing, and adopting it lets us spend the demo's time on the decision engine. Its configuration covers model routes, MCP routes, JWT validation and external authorization.

## Consequences

- We depend on a young, fast-moving project, so upgrades need testing.
- We can't change its behaviour, only configure it.
- Its Responses API support through Azure is still untested.
- LiteLLM's PyPI package was compromised in March 2026, so the fallback would need the same pinning (ADR-006).

## Alternatives Considered

- Writing our own gateway: rejected, because it's a large effort and not what makes Auro valuable.
