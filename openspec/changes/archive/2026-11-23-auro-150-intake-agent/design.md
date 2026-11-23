# Design: AURO-150 the intake agent's demo client

## Interfaces

No TypeSpec or `.proto` change. The client speaks the MCP route's existing contract (`openspec/specs/mcp-route/`) and the two token endpoints. Its own interface is the command line:

```text
auro-intake-agent search                      # beat 1: search_cases {"query": "A-1042"}
auro-intake-agent send                        # beat 2: send_case_file {"case_id": "A-1042", "to": "applicant@example.com"}
auro-intake-agent update                      # beat 3: update_case {"case_id": "A-1042", "note": "Rent supplement approved"}
auro-intake-agent retry                       # beat 3's rerun: the same update_case, once it's approved
```

`retry` sends `x-auro-approval-token` when `AURO_APPROVAL_ID` is set, and `update` never does. It's an environment variable, not a flag, because the approval ID is what a retry presents (ADR-032), so it stays off the command line. The README sets it with `read -r AURO_APPROVAL_ID`, and unsets it after. `update` and `retry` send the same `tools/call`, so nothing changes on the wire. They're two commands so each expects one outcome (Thahsan, #376, S2).

The arguments are fixed Northwind values, so nothing is typed on the presenter's command line. The settings come only from the environment. The README loads them from a mode-600 file under `~/.config/auro/` with `set -a; . <file>; set +a`, so no ID is typed or kept in shell history (AURO-122's decision 9).

| Variable | Used for |
|---|---|
| `AURO_MCP_URL` | The gateway's `/mcp` URL |
| `AURO_TOKEN_SOURCE` | `keycloak` or `entra` |
| `KEYCLOAK_TOKEN_URL`, `KEYCLOAK_INTAKE_AGENT_SECRET` | `keycloak`: client credentials for the `intake-agent` client |
| `ENTRA_TENANT_ID`, `INTAKE_AGENT_CLIENT_ID`, `INTAKE_AGENT_CERTIFICATE`, `AURO_GATEWAY_SCOPE` | `entra`: `azure-identity`'s `CertificateCredential`, with the certificate's path and the gateway app's `/.default` scope |

A missing or empty setting stops the client before any request, naming the setting and never its value.

## How it works

- **The token.** It's fetched once per run, held in memory, and never printed or logged. A token endpoint's failure prints fixed words, such as "Keycloak didn't issue a token.", and never the exception's text, because `azure-identity`'s errors can quote the tenant and client IDs.
- **The handshake.** Each run sends `initialize` with the token, then `notifications/initialized`, then the one `tools/call`. If the gateway answers with `Mcp-Session-Id`, the client sends it back on the later requests, so it works whether the listener is stateless, as today, or stateful (AURO-122's task 2.2). Task 1.1 checked the notification on a laptop stack on 19 Nov: 202 with an empty body, no `Mcp-Session-Id` from `initialize`, and no decision row. So the client sends it every time, as the MCP spec has it, and never fails on its answer.
- **Reading a reply.** A reply is plain JSON, or an event stream whose `data:` line holds the message (`deploy/compose/README.md:110`). The client sorts each reply into one of five outcomes, by these checks in order:

  | Reply | Outcome |
  |---|---|
  | HTTP 401, or HTTP 403 with no JSON-RPC message | Setup failure: "The gateway refused the intake agent's token." A token without the agent claim is refused by the MCP listener's own `authorization` rule before ExtMcp sees the call (`config/agentgateway/config.local.yaml:76-78`). Its status is unchecked, because the local realm has no client without the claim, so both are worded as a token problem |
  | Any other non-200, no message, or a JSON-RPC `error` | Setup failure: "Auro's check couldn't run: " and the error's message, such as `-32603` "guardrail check failed", or the HTTP status when there's no message |
  | `result.isError` with `Approval ID: <id>` in its text | Pending |
  | `result.isError` otherwise | Refused |
  | A result | Allowed |

  Pending and refused look alike on the wire. The gateway passes on only the reason, so `-32001` never arrives (`internal/extmcp/extmcp.go:142-154`). Only the `Approval ID:` text tells them apart: the rule's reason, then `" Approval ID: " + id` (`:145`).
- **Each beat checks what it expects.** A refusal doesn't always mean a rule refused. An Authorizer with no rules in force, such as DAE before AURO-107's re-seed, refuses every call as `isError` with only "Auro blocked this call." (`deniedReason`, `internal/extmcp/extmcp.go:45`), names no rule and writes no decision row (task 1.1's sixth fixture). So each beat knows the outcome it expects and, where the reply names one, the rule:

  | Beat | Expects |
  |---|---|
  | `search` | Allowed. An allowed reply names no rule, so only the outcome is checked |
  | `send` | Refused, with `case-files-stay-in-the-agency` in the reason |
  | `update` | Pending, with `case-updates-need-approval` in the reason |
  | `retry` | Allowed. Like `search`, only the outcome is checked |

  What it expects prints in plain words: the tool's text when allowed, "Auro refused this call: " and the reason when refused. Pending prints the reason once, which already names the rule and ends with the approval ID, then "Run `retry` once it's approved, within 15 minutes." Anything else is a setup failure, printed as "Expected <outcome> under <rule>, got: " and what came back. That catches the no-rules reply on every beat, a missing grant on `search`, and a used approval ID on `retry`, without matching one exact string. Two outcomes get words of their own:
  - **`update` allowed.** One approved, unused approval fits, such as a rehearsal's that Jordan approved within the last 15 minutes and nobody reran, so the Authorizer decides the call as a retry and lets it through (`internal/authorizer/authorizer.go:222-230`). The case really was updated, and that approval's token is now used. So `update` says so, and that running `update` again now holds the call, and exits 2.
  - **`retry` pending.** Four causes, and one reply can't tell them apart (Thahsan, #376, S4):
    - **Not approved yet**, such as `retry` run a moment before Jordan's click lands. Nothing approved fits, so the Authorizer reuses the waiting approval (`internal/approvals/retries.go:107-118`, `internal/authorizer/authorizer.go:236-238`): the same ID `update` printed, and no new card. The likeliest slip on the day.
    - **The 15 minutes ran out** after Jordan approved (`internal/approvals/decide.go:100`). Nothing fits and nothing waits, so a new approval opens (`authorizer.go:241`): a new ID, and a new card to Jordan.
    - **Two approved leftovers fit**, so the Authorizer reuses the waiting approval or opens a new one (`authorizer.go:231-241`).
    - **The Finance lead denied it.** A denied approval is neither approved nor waiting (`internal/approvals/queries.sql:182-199`), so a new approval opens: a new ID, and a new card to the Finance lead. Not in the demo's script, where Jordan approves.

    One instruction fits all four, worded around the ID `retry` just printed: that approval isn't approved yet. Once a Finance lead approves it, run `retry` again, and if it's still pending, set `AURO_APPROVAL_ID` to that ID and run `retry`. If it isn't the ID `update` printed, a new request has gone to the Finance lead, because the first was denied, ran out or was used. Don't set `AURO_APPROVAL_ID` before that approval is approved: the token check wants an approved approval (`internal/approvals/queries.sql:173-178`), so the attempt is recorded as a deny, "The approval token isn't valid." (`authorizer.go:197-200`), between the pending and the allow on the console's decisions. `retry` exits 2.
- **Beat 3's retry.** The presenter runs `retry` after a Finance lead approves. ADR-032 matches a retry on actor, person, action and resource, never on a session, so a fresh process finds the approval. With no header, it goes through only when exactly one approved, unused approval fits (`internal/approvals/queries.sql:182`). `AURO_APPROVAL_ID` sends `x-auro-approval-token` instead, for when two fit, and only once the approval it names is approved. The approval ID is bound to the intake agent, works once and lasts 15 minutes, so showing it on screen is fine. It's never logged, and never on a command line.
- **Beat 3's states.** What the Authorizer answers for each set of the intake agent's approvals on `case-system.update-case`, by command. A waiting approval lasts the rule's `@expires`, a day (`internal/approvals/open.go:59`). An approved one's token lasts 15 minutes (`:38`), and works once. The client's words for each are above. "New" means a new approval and a new card.

  | Approvals present | `update` | `retry`, no header | `retry` with `AURO_APPROVAL_ID` |
  |---|---|---|---|
  | None, or only expired, used or denied ones | Pending, new | Pending, new | Refused: "The approval token isn't valid.", a deny row |
  | One waiting | Pending, the same ID, no card | Pending, the same ID | Refused, a deny row |
  | One approved, unused | Allowed, and the approval is used | Allowed | Allowed |
  | Two approved, unused | Pending, the waiting one reused or new | Pending, the waiting one reused or new | Allowed, when it names one of the two |

  `update` never sends the header. Every row was traced through `Retries.Find`, `FittingApprovals`, `WaitingApproval`, `LiveApproval` and `Decide` (`internal/approvals/retries.go:90-120`, `internal/approvals/queries.sql:173-199`, `internal/authorizer/authorizer.go:197-241`).
- **Exit codes.** 0 allowed, 1 the expected refusal or pending, 2 a setup failure, an unexpected outcome or a missing setting.

## Test strategy

T1, so there are no locked tests.

- **Fixtures from a real gateway.** `deploy/compose/README.md:110-116` describes the replies but doesn't record them. So task 1.1 captured them on a laptop stack (`make up`, `make db-reset`) on 19 Nov, in one session: `initialize`'s event stream, the notification's 202, the allowed event stream for `search_cases`, the deny for `send_case_file`, the pending reply for `update_case`, and, with the seeded apply set to `failed` so no rules were in force, `search_cases`'s "Auro blocked this call.". They're kept outside the repo until `-Client` adds them. Each fixture keeps the whole HTTP reply, its content type and the whole tool result, `isError` and the content blocks included, not just the text. The real approval ID is swapped for `00000000-0000-0000-0000-000000000150`, so the tests are deterministic and no retry credential is committed. A comment in the fixture file names the commit it was captured at.
- **pytest, run by `make check`,** against `httpx.MockTransport` serving those fixtures, so no network and no gateway:
  - the handshake: `initialize`, `notifications/initialized`, then the call, with `Mcp-Session-Id` sent back when the gateway sets it, and not sent when it doesn't;
  - a notification answered with an error, or any status, doesn't fail the beat;
  - each beat allowed and refused, from the captured replies;
  - pending, from the captured reply, so a change to the Authorizer's wording breaks a test, not the demo;
  - an unexpected outcome as a setup failure: the no-rules reply on each beat, `search` refused, `send` refused under another rule, and `update` refused;
  - `update` allowed, worded as a leftover approval's, and `retry` pending, with the `AURO_APPROVAL_ID` hint;
  - `retry` with no header, and with `AURO_APPROVAL_ID`, which sends the header, and `update`, which never does;
  - the 401, a 403 with no message, another status with no message, and the `-32603`, as setup failures, worded apart from a rule's refusal;
  - each missing setting, with no value in the message;
  - and a canary token, secret, client ID and certificate path that never appear in output or logs, and a canary `AURO_APPROVAL_ID` that never appears in the logs. The approval ID may show on screen, as the gateway's own pending reply carries it.
  - The Keycloak and Entra token sources are tested behind a small interface. `CertificateCredential` is faked, never called.
- **Walkthrough,** as the spec's two walkthrough scenarios: on a laptop stack with the Keycloak token, then on UAT with the certificate.

## Non-functional requirements

- **Security:** no token, secret, tenant, client ID or certificate path in output, logs or the repo. Settings come from the environment only. The certificate's private key stays in `~/.config/auro/` (AURO-122's task 1.6).
- **Vendor boundary (ADR-009):** `azure-identity` and the Keycloak and Entra token sources live only in this demo client, which no core package imports. No rule, seed or gateway setting changes, so no vendor reaches the core.
- **Privacy:** Northwind's fictional values only. The client prints the case system's answer, which is fictional data.
- **Performance:** each request times out after 30 s. A beat is three requests.
- **Accessibility:** N/A, terminal output only.

## Rollout and rollback

Nothing deploys. The presenter runs it from a laptop with `uv run --directory python auro-intake-agent …`. Rolling back means reverting the PR, which leaves the gate with no fallback.

## Observability

The client logs nothing, by design: it would only have a token, IDs and the case system's answers to log. The presenter's output says what Auro did on each beat, and the console's decisions screen and `decisions.decision` show the row, with actor `intake-agent` and no person. Those two are how we'd know within the hour, and they're what the walkthrough checks.

## Risks

- **A leftover approval from a rehearsal.** Two kinds behave differently (Thahsan, #376, S2 and S3):
  - **Approved but never used** lasts 15 minutes (`RetryWindow`, `internal/approvals/open.go:38`). With one, the demo's `update` goes straight through as a retry, and the client says so (above). It doesn't show in the console's inbox, which lists pending approvals (`console/src/features/approvals/sections/ApprovalInboxSection.tsx:24`), so an empty inbox doesn't rule it out → run `retry` to use it up, or wait the 15 minutes. With two, `retry` stays pending → `AURO_APPROVAL_ID`.
  - **Unanswered** lasts as long as the rule's `@expires`, a day for `case-updates-need-approval` (`internal/approvals/open.go:59`). Until then, a held call reuses it rather than opening another (`internal/approvals/queries.sql:191-199`), so the demo's `update` comes back pending with the rehearsal's approval ID, and no new card goes out → deny it in the inbox.
  - **The calendar.** The rehearsal on Mon 30 Nov is within a day of the demo on Tue 1 Dec. So the README's pre-demo checklist clears both kinds after the last rehearsal, unless a UAT reset runs in between.
- **A third run of beat 3 sends Jordan a second card.** Once the approval is used, an `update` finds no fit and opens a new approval (`Retries.Find` and `Retries.Open`, `internal/approvals/retries.go:90` and `:144`). A `retry` with the used ID is refused, "The approval token isn't valid." → the README says so.
- **The Authorizer's reason changes wording** → the fixture test fails first.

## Stop and amend, specific to this plan

- The fallback needs a change to a rule, the seed, the gateway's config or the case system. Raise it on AURO-122.
- UAT needs a credential other than task 1.6's certificate.

## I'm not sure about

Thahsan answered task 0.1's four questions on #376 (19 Nov):

- **Friday's check runs on a laptop stack**, not DAE. Task 1.1's fixtures came from one, `develop` has AURO-107, AURO-30, AURO-114 and AURO-132's inbox, and it needs no way into DAE. AURO-150's first "Done when" line changes in Plane to match, agreed with Chamika, so the final PR isn't reviewed against a line it can't meet.
- **Reaching DAE isn't needed for Friday.** If the beats are walked on DAE later, the client runs in a throwaway container on `auro-dae`'s network, as AURO-122's task 5.2 does on UAT, so no tunnel is left open.
- **Jordan approves on UAT in AURO-132's inbox.** Thahsan adds `a3f854c3` to AURO-122's task 5.1 cherry-picks for `release-0.2.0`, since the primary path's pending beat needs it too. AURO-29's bot isn't on `develop`, so Monday doesn't count on it.
- **The client is the workspace's sixth member**, beside the four services and `models`. It shares the pins, `make check` and Dependabot, and costs one `COPY` line in each Python Dockerfile.

Still open:

- **Gate timing.** Monday's check needs AURO-122's tasks 5.1, 5.2 and 5.3. Tue 24 Nov is Poya. If any of them slips, the fallback reaches the gate proven only on a laptop.
