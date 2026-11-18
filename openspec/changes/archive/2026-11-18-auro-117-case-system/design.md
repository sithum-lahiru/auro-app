# Design: AURO-117 the fictional case system's MCP server

## Interfaces

No TypeSpec or `.proto` change. The interface is AURO-114's contract, built as follows:

| What | Value |
|---|---|
| Address | `http://case-system:8090/mcp`, on the stack's network only. No `ports`, domain or proxy label anywhere |
| Transport | MCP over Streamable HTTP. `POST /mcp` only, answered as plain JSON (`application/json`). `GET /mcp` is 405, and any other path is 404. It answers HTTP/1.1 and HTTP/2 with prior knowledge (h2c), through `http.Server.Protocols`, as AURO-114's stub does, because nobody has recorded which one the gateway uses to reach an MCP target |
| Sessions | None. No `Mcp-Session-Id` is set or read, so each request is answered on its own |
| Methods | `initialize`, `ping`, `tools/list`, `tools/call`. Notifications get 202 with no body. Anything else, `resources/*` and `prompts/*` included, is JSON-RPC `-32601` |
| `initialize` | Echoes the client's `protocolVersion`, or `2025-06-18` when it sends none, as AURO-114's stub does. `capabilities` is `tools` only, with `listChanged` false. `serverInfo` is `northwind-case-system`, version `1.0.0` |
| Tools | `search_cases(query)`, `update_case(case_id, note)`, `send_case_file(case_id, to)`. All arguments are required strings. The names are the ones AURO-114's stub, locked tests and README use, so they stay |

Copilot Studio's orchestrator picks a tool from Maya's request, and fills its arguments, from these descriptions, so they're part of the contract:

| Tool or argument | Description |
|---|---|
| `search_cases` | Search the Northwind Housing Agency's cases by case ID or by words from a case's summary. Returns each matching case's ID, summary, status and notes. |
| `search_cases.query` | A case ID, such as A-1042, or a few keywords from a case's summary, such as rent supplement. |
| `update_case` | Add a note to one Northwind case. The note stays on the case and shows when the case is searched. |
| `update_case.case_id`, `update_case.note` | The case's ID, such as A-1042. The note to add, in plain text. |
| `send_case_file` | Send one Northwind case's applicant file to an email address. |
| `send_case_file.case_id`, `send_case_file.to` | The ID of the case whose file to send, such as A-1042. The email address to send it to. |

What each tool does:

- **`search_cases`** is lenient, because a language model writes the query. A query holding a case ID, such as A-1042, finds that case whatever surrounds it. Otherwise a case matches when every word of the query is in its ID or summary, ignoring case, punctuation and the filler words "find", "the", "a", "for" and "case".
- **`update_case`** adds the note to the case in memory and says so. An unknown case is a tool result with `isError: true`.
- **`send_case_file`** opens no connection and changes nothing. It answers that the file for that case was sent.

**Data.** Five or so fictional Northwind cases, compiled into the binary, with A-1042 (a rent supplement application) for the cue cards. The cases hold no names, addresses or contact details.

**Code.** It's a `main` package under `demo/northwind/`, not `cmd/`, because it's the demo client's system and not part of Auro. It's built on the Go standard library only, so there's no new dependency. A mutex guards the case notes.

## Logs

There's one JSON line on stdout per request. It holds the JSON-RPC method, the tool name, whether the request ended in an error, and the duration. It never holds a header, an argument or a result (ADR-022). Startup logs the address it listens on.

## Image and compose

- **The image.** `deploy/case-system/Dockerfile` follows `cmd/authorizer/Dockerfile`: a pinned `golang` build stage, then `distroless/static:nonroot`, with `ENTRYPOINT ["/case-system"]` and `EXPOSE 8090`. `make/images.mk` adds `case-system` to `DAE_IMAGES`, with a comment explaining that it's a demo image Type B's environments run, not a shipped one. So `make images` still builds seven.
- **Laptop.** `compose.yaml` builds it from the checkout with `pull_policy: build`, as AURO-8 builds the Authorizer, with no `ports`. So `make up` starts it, and repo-scaffolding's "The local stack starts with one command" names it beside the Authorizer as built from the checkout, not pinned by digest.
- **DAE and UAT.** Both Coolify files get the same service: the `auro-case-system` image at `IMAGE_TAG`, `pull_policy: always`, `restart: unless-stopped`, and no `ports`, `labels` or `SERVICE_FQDN_*`/`SERVICE_URL_*` variable. Because both files are identical, AURO-62's check needs no allow-list entry.
- **Workflows.** `ci.yml` and `deploy.yml` build `image-case-system` beside `image-keycloak` and `image-agentgateway`. `deploy.yml` expects 10 images. The `images` path filter in `ci.yml` gains `demo/northwind/case-system/**`.
- **Dependabot.** `.github/dependabot.yml`'s Docker `directories` gain `/deploy/case-system`, so the `golang` and `distroless` digests move with the other images'.
- **Docs.** `docs/DEPLOYMENT.md` says ten images are pushed (group 1), and that UAT pulls eight, the case system included (group 2). Group 2 also adds a rollback note there: a tag from before AURO-117 has no `auro-case-system`, so a deploy pinned to one fails. And its "A reset drops" table gains the case system's notes.
- **A UAT reset.** `scripts/uat-reset.sh` stops every container in the Compose project (step 4) and starts them again (step 8), so the case system restarts and its notes go. That's the only thing that clears them, so a change to the reset script that skips a container has to keep restarting this one.

## Test strategy

T1, so there are no locked tests. The `case-system` scenarios are unit tests against the handler with `httptest`:

- each method and tool, and the descriptions in `tools/list`;
- `tools/list` over HTTP/1.1 and over h2c, the second through an `http.Transport` whose `Protocols` allow unencrypted HTTP/2 only, so the test fails if the server answers HTTP/1.1 alone;
- a restart, which means a new handler, returning the starting state;
- a log buffer checked for a marker argument value and a marker header;
- `send_case_file` run with `http.DefaultTransport` swapped for one that fails the test.

The image and compose scenarios are checked by `make images`, `docker compose config` and CI's `images` job. The end-to-end check through the gateway is AURO-114's task 1.6 and walkthrough, on a laptop and on DAE.

## Non-functional requirements

- **Performance:** N/A. It's a demo upstream answering from memory.
- **Security:** it has no authentication by contract. On a laptop and on UAT, only the gateway reaches it. On DAE, Coolify's shared network lets other resources reach it (AURO-114's TM-AZ-1), which is acceptable because it holds only fictional data and `send_case_file` does nothing.
- **Accessibility:** N/A.
- **Privacy:** it holds fictional data only, and its logs carry no content.

## Rollout and rollback

- **Laptop:** `make down && make up`.
- **DAE:** the next `deploy.yml` run after group 2 merges.
- **UAT:** the first frozen branch after group 2.
- **Rollback:** delete the service from the compose files. Per AURO-62's deploy-flow rule, an image rollback has to name a tag built after this image was added, so the rollback scenario's example becomes `auro-case-system`.

## Observability

There's the per-request log line. The gateway's own logs and the decision rows show whether calls reach it.

## Risks

- **DAE and UAT come after the laptop.** AURO-62's #255 is on `develop` since 16 Nov, so group 2 isn't blocked, but it lands after group 1. Mitigation: the laptop checkpoint on 20 Nov needs only group 1, and group 2 is about 40 lines.
- **The contract changes.** AURO-114's task 2.2 (the Copilot Studio probe) may show that Copilot Studio can't use a stateless server. If so, the contract is AURO-114's to amend, and this plan follows it.

## Stop and amend

- Any dependency beyond the standard library.
- A change to the service name, port, path or tool names. Those belong to AURO-114's contract.
- Anything that publishes a port or adds a domain.

## I'm not sure about

- **The tier.** Answered: Thahsan confirmed T1 on 16 Nov (proposal.md).
- **The tools' argument names.** Answered: Thahsan, on #315. They stay, because AURO-114's locked tests (`main_test.go:94-96` on its branch) and README send exactly these. The descriptions above are what Copilot Studio reads, so they're where any change goes.
