Tier: T2

# AURO-210: Claude through the gateway, as an approved model on UAT

Plane: AURO-210, "Claude through the gateway: an approved Claude model on UAT". Author: Kasun (`kasun`). Reviewer: Thahsan, who also writes the locked tests (ADR-008). Due merged by Wed 16 Dec, for the CMHC build on Fri 18 Dec. It's one of the three things the Sprint 2 plan of 30 Nov keeps if the sprint slips.

## Why

Northwind can call only two models through the gateway: `model-x` (OpenAI, US) and `model-y` (Azure OpenAI, Canada East). The gateway already declares an Anthropic provider, tested against a stub since AURO-7, but no model uses it. So no Claude call can be routed, decided or logged, and the CMHC build needs one.

Who has it: anyone at the CMHC build who expects Claude to be one of the governed models. That's the presenter, the client, and the auditor reading the Audit trail.

Tier T2: it changes the gateway's routing config, which is on the request path, and three locked scenarios name exactly `model-x` and `model-y`.

## What Changes

- **A third registered model, `model-c`, "Model C".** Northwind's seed adds it as a `model` resource with residency `US`. Its `registry.model` row names the Anthropic provider and Claude Sonnet 5.5, `claude-sonnet-5-5`, Thahsan's pick in the plan review. Its approval allows `internal` and `public` data, as Model X's does. Like the other two, the key and the display name name no vendor (ADR-009). `model-z` stays the codebase's stock unregistered model.
- **The gateway routes it to Claude.** Both config files gain `target-model-c`, on the `anthropic` provider in `config.yaml` and the `local` provider in `config.local.yaml`, and a virtual model `model-c`. Each virtual model has one conditional target per registered key, so all three now route to `model-c` as well as `model-x` and `model-y`.
- **The existing rules cover it.** No rule changes:
  - The intake agent may call any model.
  - `model-approval` lets `model-c` take only `internal` and `public` data.
  - `pii-to-approved-model` moves a `pii` call to `model-y`, as it does for `model-x`.

  `cases.yaml` gains the two cases that show this.
- **ADR-036 allows a demo model outside Canada.** ADR-010 puts the demo's models in Canada East, and UAT has never served a model from anywhere else. The ADR allows one, for `internal` and `public` data only, with its key held as ADR-010's demo secrets are. It also records the limit: a call the caller labels `pii` goes to Model Y, but Auro doesn't read the prompt, so the demo sends Model C only Northwind's fictional data.
- **The approved list names the model the gateway pins.** `models.yaml`'s Claude entry names Sonnet 4.5, which Anthropic retired on 30 Nov 2026, so it's corrected.
- **Claude Sonnet 5.5 is called for real before the tests.** A throwaway live check through the pinned gateway image with the real key: plain, streamed and tool requests, and a plain request with a `temperature`, which current Claude models refuse. Current Claude models refuse a forced `tool_choice`, think by default and can stop with `refusal`, none of which AURO-7's stub showed.
- **UAT gets a real Anthropic key** in `auro-uat`'s environment in Coolify, in place of the placeholder. The key never goes in the repo, a ticket or a log.
- **The walkthrough checks it on UAT.** The intake agent says hello to `model-c` and gets a completion. Its decision is an `allow` on Model C, in `/decisions` (the Audit trail). A call with `pii` is moved to Model Y. The token comes from a day-long certificate of the walk's own, because AURO-122's fallback certificate expires on 7 Dec. It reaches the call on stdin, never on a command line.

## Non-goals

- **The Messages API.** The gateway serves Chat Completions only, so Claude Code and Claude's own apps can't point at it. This is out of scope per the ticket. Raise it with Thahsan if the CMHC scope needs it.
- **A public model route on UAT.** Only `/mcp` has a domain (AURO-122). The walkthrough calls the model route from inside `auro-uat`'s network.
- **Personal information to Claude.** Model C isn't approved for `pii`, and a call labelled `pii` goes to Model Y. Auro reads the caller's label, not the prompt, so the demo sends Model C only Northwind's fictional data (ADR-036).
- **New rules, or a rule that names Model C.**
- **Client production.** ADR-036 is for the demo. Client installs keep ADR-010's and ADR-020's rules.
- **DAE's real keys.** DAE keeps its placeholder Anthropic key, as it does its other keys until its runbook has walked them, so a `model-c` call on DAE gets Anthropic's refusal.
- **A console change.** Model C shows in the Audit trail and the Overview by its display name, as the other two do.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `model-gateway`: the public names become exactly `model-x`, `model-y` and `model-c`. `model-c` reaches the Anthropic backend with the pinned Claude model, and its tool call is sent with `tool_choice: "auto"`.
- `gateway-decisions`: callers may ask for `model-c`, and the routes table has a target per registered key, three of them.
- `repo-scaffolding`: on a laptop, `model-c` reaches the local model like the other two.
- `demo-environment`:
  - The seed registers Model C, approved for `internal` and `public`, and the approved list names its model.
  - UAT's Azure models stay as they are, and Model C is the one model outside Azure, under ADR-036.
  - The walkthrough's Claude call on UAT is allowed and logged.

## Impact

- **Config, request path:** `config/agentgateway/config.yaml` and `config.local.yaml`. The `auro-agentgateway` image bakes in `config.yaml`, so it's rebuilt by the next deploy. No Go, Python or Authorizer code changes, because the Authorizer reads models from the registry.
- **Seed and Northwind's data:**
  - `demo/northwind/seed.sql` gains one `registry.resource` row (`5eed0400-…-00000000000f`), one `registry.model` row and one `registry.model_approval` row (`5eed0500-…-000000000003`).
  - `demo/northwind/cases.yaml` gains two cases.
  - `demo/northwind/resources/models.yaml`'s Claude entry names the pinned model.
  - No migration and no schema change.
- **ADRs:** a new `docs/adrs/adr-036-…`, and its row in `docs/adrs/README.md`. ADR-035 is AURO-20's.
- **Deploy:** `deploy/compose/coolify.uat.yaml` and `coolify.uat.env.example` stop saying UAT calls no Anthropic model. The compose files' variables don't change.
- **Docs:**
  - `deploy/compose/README.md`'s "Check the hosted routes", which names the two models.
  - `demo/northwind/WALKTHROUGH.md`, a new beat for Model C on UAT.
  - `docs/DEPLOYMENT.md`, UAT's Anthropic key.
  - `deploy/entra/README.md`, the intake agent app's day-long certificate for the walk.
- **Locked tests from earlier changes that this change outdates:** AURO-7's "the models are listed" and AURO-8's "the routes" each want exactly `model-x` and `model-y`. They stay as locked and aren't edited. This change's deltas restate them, and its own locked tests check three names (ADR-008). Nothing locked names `model-c`.
- **Plans in flight:** AURO-74 (Sabesan) plans comment-only changes to `demo/northwind/seed.sql` and `demo/northwind/cases.yaml`. AURO-149 (Kishon) names `coolify.uat.yaml`, but doesn't change it yet. See design.md, "Clashes".
- **No** new endpoint, flag, dependency, migration or contract change.
