# ADR-005: Python Stack

## Status

Accepted

## Date

2026-10-30

## Decision

Connect, Evidence, Redact and the Teams bot are written in Python 3.13, as members of one uv workspace.

| Concern | Choice |
|---|---|
| Tooling | uv, ruff, pyright, pytest |
| HTTP services | FastAPI |
| Shared models | Pydantic, generated with `datamodel-code-generator` |
| Microsoft 365 Copilot activity | `microsoft-agents-m365copilot`, `msgraph-sdk`, `httpx` and `azure-identity` |
| Teams bot | `microsoft-teams-apps` |
| MCP connectors | The official `mcp` SDK |
| Redaction | Presidio |
| Evidence packs | Jinja2 and WeasyPrint |

Python services never touch Go-owned tables. They read and write through the Auro API.

Demo agents use the OpenAI SDK pointed at the gateway, plus an MCP client, with no agent framework. They are demo code, and the product doesn't depend on them.

## Rationale

The pack puts Connect, Evidence and Redact in Python, and Microsoft ships maintained Python libraries for both Copilot activity and Teams. Keeping the Teams bot in Python means client clusters run Go and Python only. A Node runtime is what we avoided by serving the console from Go, so the bot shouldn't bring one back. Going through the Auro API keeps one owner for the schema, and the hash-chained decision log needs one ordered writer.

## Consequences

- Client installs ship two runtimes, not three.
- Developers with a JavaScript background work in Python on the Teams bot, with a higher ramp-up cost.
- WeasyPrint needs system libraries in its image.
- The Auro API has to expose everything these services need.

## Alternatives Considered

- A TypeScript Teams bot on `@microsoft/teams.apps`: rejected, because it would put Node in client clusters.
- A Go Teams bot: rejected, because Microsoft offers no Go SDK, so we would hand-write the protocol.
- An agent framework for the demo agents: rejected, because they only need to call the gateway and MCP tools, and the approval retry works with any client.
