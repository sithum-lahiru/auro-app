# ADR-018: Adopt agentgateway, with a Fallback

## Status

Accepted

## Date

2026-10-30

## Decision

agentgateway is the single door for our own agents' model and MCP traffic. This answers pack ADR 07.

- We use it as configuration only, pinned by digest.
- It calls the Authorizer through `ext_authz` on every request, forwarding the request body so the Authorizer can read the model and tool.
- MCP tool filtering and tool-call decisions go through its ExtMcp processor.
- **Fallback:** if agentgateway blocks us, we use LiteLLM for model routes plus a thin Go MCP proxy.

The test on Thu 5 Nov 2026 kept agentgateway. [Spike AURO-7](https://github.com/Type-B-Digital/auro/tree/AURO-7/mthahzan/Gateway-Spike/spikes/gateway) ran v1.7.0 against ten checks, and it passed every check that would have triggered the fallback:

- The Authorizer receives the body.
- Its deny reason and approval ID reach the client.
- The gateway fails closed when the Authorizer is down, slow or erroring.
- Verified JWT claims reach the Authorizer.

MCP filtering, streaming, routing chosen by the Authorizer, body redaction and tracing without prompt text passed too. The `ext_authz` hop added under 0.4 ms at p95. Azure's request shape is right for Chat Completions and the Responses API. On 10 Nov both ran through the gateway against Azure, keyless, on a test subscription's Global Standard deployment on a Canada East resource. A Standard deployment in Canada East hasn't run yet.

## Rationale

The gateway is plumbing, and adopting it lets us spend the demo's time on the decision engine. Its configuration covers model routes, MCP routes, JWT validation and external authorization.

## Consequences

- We depend on a young, fast-moving project, so upgrades need testing. The spike's checks are the start of that test.
- We can't change its behaviour, only configure it. Several defaults are unsafe for us, so the config sets them explicitly, each in the ticket that adds its block: B-001 sets the session key and a credential on every hosted provider, with no overridden host, and B-002, which wires the gateway to the Authorizer, sets the JWT mode, the failure mode and the body limits. The spike's README lists them.
- Both Azure APIs, Chat Completions and Responses, ran through the gateway against Azure on 10 Nov 2026, with Entra's client-secret credential and key access off, on a test subscription's Global Standard deployment. A Standard deployment in Canada East hasn't run yet.
- When ExtMcp rejects a tool call, the agent gets a tool result holding only the reason, so a pending call's approval ID travels in the reason text.
- Two open agentgateway issues limit ExtMcp: error responses and server-initiated messages skip it ([#4245](https://github.com/agentgateway/agentgateway/issues/4245)), and fan-out can reach denied targets ([#3586](https://github.com/agentgateway/agentgateway/issues/3586)). We keep one MCP target per route.
- The gateway reports each model call the Authorizer allowed back to it over OTLP, after the response, with the model the provider says served it (AURO-336). The report is metadata only, and the call never waits for it.
- LiteLLM's PyPI package was compromised in March 2026, so the fallback would need the same pinning (ADR-006).

## Alternatives Considered

- Writing our own gateway: rejected, because it's a large effort and not what makes Auro valuable.
