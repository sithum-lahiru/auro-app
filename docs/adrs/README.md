# Architecture Decision Records

The rules for these records are in [ADR-000](adr-000-record-architecture-decisions.md).

## Accepted

| ADR | Title | Answers | Overrides |
|---|---|---|---|
| [000](adr-000-record-architecture-decisions.md) | Record Architecture Decisions | None | None |
| [001](adr-001-use-ai-coding-agents.md) | Use AI Coding Agents | None | Sprint plan, ways of working |
| [002](adr-002-adopt-a-monorepo.md) | Adopt a Monorepo | None | Architecture section 13, A-002 |
| [003](adr-003-follow-the-company-branching-and-release-model.md) | Follow the Company Branching and Release Model | None | Architecture section 8, A-002 |
| [004](adr-004-go-stack.md) | Go Stack | None | None |
| [005](adr-005-python-stack.md) | Python Stack | None | None |
| [006](adr-006-platform-toolchain.md) | Platform Toolchain | None | None |
| [007](adr-007-adopt-plan-driven-development.md) | Adopt Plan Driven Development | None | Sprint plan, ways of working; A-006 |
| [008](adr-008-verify-changes-independently.md) | Verify Changes Independently | None | None |
| [009](adr-009-keep-vendor-specifics-in-adapters.md) | Keep Vendor Specifics in Adapters | None | Architecture section 7 |
| [010](adr-010-run-on-azure-first.md) | Run on Azure First | Pack ADRs 02, 08 | None |
| [011](adr-011-run-one-deployment-per-client.md) | Run One Deployment per Client | Pack ADR 17 | None |
| [012](adr-012-use-oidc-with-per-issuer-claim-mapping.md) | Use OIDC with Per-Issuer Claim Mapping | None | B-002, sprint plan, Architecture section 7 |
| [013](adr-013-use-one-set-of-entra-apps-per-client.md) | Use One Set of Entra Apps per Client | Pack ADR 06 | Pack ADR 06 |
| [014](adr-014-use-typespec-for-api-contracts.md) | Use TypeSpec for API Contracts | None | None |
| [015](adr-015-use-a-vite-app-for-the-console-served-by-go.md) | Use a Vite App for the Console, Served by Go | None | U-001, Architecture sections 3 and 13 |
| [016](adr-016-use-tailwind-and-react-aria-for-ui-components.md) | Use Tailwind and React Aria for UI Components | None | U-001 |
| [017](adr-017-console-component-architecture-pattern.md) | Console Component Architecture Pattern | None | None |
| [018](adr-018-adopt-agentgateway-with-a-fallback.md) | Adopt agentgateway, with a Fallback | Pack ADR 07 | None |
| [019](adr-019-use-ollama-for-dev-and-vllm-in-the-cloud.md) | Use Ollama for Dev and vLLM in the Cloud | Pack ADR 05 | None |
| [020](adr-020-use-keyless-access-for-azure-models.md) | Use Keyless Access for Azure Models | Pack ADR 13 | Pack ADR 13, mockups |
| [021](adr-021-store-the-decision-log-in-append-only-postgres.md) | Store the Decision Log in Append-Only Postgres | Pack ADR 03 | None |
| [022](adr-022-store-metadata-not-content-in-the-decision-log.md) | Store Metadata, Not Content, in the Decision Log | Pack ADR 10 | None |
| [023](adr-023-keep-the-hook-under-300-ms-with-a-hard-deadline.md) | Keep the Hook Under 300 ms, with a Hard Deadline | Pack ADR 12 | None |
| [024](adr-024-use-retry-with-an-approval-token.md) | Use Retry with an Approval Token | Pack ADR 04 | None |
| [025](adr-025-build-a-custom-teams-bot-for-approvals.md) | Build a Custom Teams Bot for Approvals | None | T-005 |
| [026](adr-026-put-the-policy-test-runner-in-the-go-cli.md) | Put the Policy Test Runner in the Go CLI | None | D-005 |
| [027](adr-027-use-postgres-for-background-jobs.md) | Use Postgres for Background Jobs | None | None |
| [028](adr-028-go-package-architecture-pattern.md) | Go Package Architecture Pattern | None | None |
| [029](adr-029-use-cedar-for-policy-rules.md) | Use Cedar for Policy Rules | Pack ADRs 01, 09 | None |
| [030](adr-030-http-api-conventions.md) | HTTP API Conventions | None | None |
| [031](adr-031-authorizer-decision-conventions.md) | Authorizer Decision Conventions | None | None |
| [032](adr-032-open-approvals-in-the-authorizer-and-retry-by-approval.md) | Open Approvals in the Authorizer, and Retry by Approval | None | None |
| [033](adr-033-allow-a-summary-singletons-and-plural-filters-in-the-api.md) | Allow a Summary, Singletons and Plural Filters in the API | None | None |
| [034](adr-034-agents-keep-tickets-current-in-plane.md) | Agents Keep Tickets Current in Plane | None | None |
| [035](adr-035-identity-for-agents.md) | Identity for Agents | Pack ADR 16 | None |
| [036](adr-036-serve-a-us-model-for-internal-and-public-data-on-the-demo.md) | Serve a US Model for Internal and Public Data on the Demo | None | None |
| [037](adr-037-share-rules-across-policies-and-scope-each-side.md) | Share Rules Across Policies, and Scope Each Side | None | Pack ADR 15, in part |

## Planned

These are in planned order. Each number is taken when its pull request opens.

**Waiting on Sprint 0 results:**

1. Write Policies in YAML, Compiled to Cedar (A-007)
2. Behaviour When Auro Is Down (product owner's call, hook stall test)

**Later, by 30 Nov:** how default policies ship, open source vs ours, labels consumed but never produced, whether we check model responses.

**Later, by 29 Jan:** client upgrades, evidence retention, monitoring Auro itself.

## Pack decisions

Pack numbers are not our numbers. This table shows where each one is answered.

| Pack ADR | Decision | Where it's answered |
|---|---|---|
| 01 | Policy engine | [ADR-029](adr-029-use-cedar-for-policy-rules.md) |
| 02 | First cloud | Superseded by pack ADR 08, see [ADR-010](adr-010-run-on-azure-first.md) |
| 03 | Decision log store | [ADR-021](adr-021-store-the-decision-log-in-append-only-postgres.md) |
| 04 | Approval mechanism | [ADR-024](adr-024-use-retry-with-an-approval-token.md) |
| 05 | Local model runtime | [ADR-019](adr-019-use-ollama-for-dev-and-vllm-in-the-cloud.md) |
| 06 | Microsoft access | [ADR-013](adr-013-use-one-set-of-entra-apps-per-client.md) (overrides) |
| 07 | Proxy fallback | [ADR-018](adr-018-adopt-agentgateway-with-a-fallback.md) |
| 08 | First cloud | [ADR-010](adr-010-run-on-azure-first.md) |
| 09 | Policy engine, revisited | [ADR-029](adr-029-use-cedar-for-policy-rules.md) |
| 10 | What the decision log stores | [ADR-022](adr-022-store-metadata-not-content-in-the-decision-log.md) (extends) |
| 11 | Behaviour when Auro is down | Planned: Behaviour When Auro Is Down |
| 12 | Hook latency budget | [ADR-023](adr-023-keep-the-hook-under-300-ms-with-a-hard-deadline.md) (extends) |
| 13 | Model provider keys | [ADR-020](adr-020-use-keyless-access-for-azure-models.md) (overrides) |
| 14 | How policies are written | Planned: Write Policies in YAML, Compiled to Cedar |
| 15 | How default policies ship | Later, by 30 Nov |
| 16 | Identity for agents | [ADR-035](adr-035-identity-for-agents.md) |
| 17 | Tenancy | [ADR-011](adr-011-run-one-deployment-per-client.md) |
| 18 | Open source vs ours | Later, by 30 Nov |
| 19 | Upgrades | Later, by 29 Jan |
| 20 | Evidence retention | Later, by 29 Jan |
| 21 | Monitoring Auro itself | Later, by 29 Jan |
