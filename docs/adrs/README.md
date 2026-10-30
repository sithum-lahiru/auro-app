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

## Planned

These are in planned order. Each number is taken when its pull request opens.

**Ready to accept during Sprint 0:**

1. Keep Vendor Specifics in Adapters
2. Run on Azure First
3. Run One Deployment per Client
4. Use OIDC with Per-Issuer Claim Mapping
5. Use One Set of Entra Apps per Client
6. Use TypeSpec for API Contracts
7. Use a Vite App for the Console, Served by Go
8. Use Tailwind and React Aria for UI Components
9. Console Component Architecture Pattern
10. Adopt agentgateway, with a Fallback
11. Use Ollama for Dev and vLLM in the Cloud
12. Use Keyless Access for Azure Models
13. Store the Decision Log in Append-Only Postgres
14. Store Metadata, Not Content, in the Decision Log
15. Keep the Hook Under 300 ms, with a Hard Deadline
16. Use Retry with an Approval Token
17. Build a Custom Teams Bot for Approvals
18. Put the Policy Test Runner in the Go CLI
19. Use Postgres for Background Jobs

**Waiting on Sprint 0 results:**

20. Policy Engine (A-007)
21. Write Policies in YAML, Compiled to the Engine (A-007)
22. Behaviour When Auro Is Down (product owner's call, hook stall test)

**Later, by 30 Nov:** agent identity, how default policies ship, open source vs ours, labels consumed but never produced, whether we check model responses.

**Later, by 29 Jan:** client upgrades, evidence retention, monitoring Auro itself.

## Pack decisions

Pack numbers are not our numbers. This table shows where each one is answered.

| Pack ADR | Decision | Where it's answered |
|---|---|---|
| 01 | Policy engine | Planned: Policy Engine |
| 02 | First cloud | Superseded by pack ADR 08 |
| 03 | Decision log store | Planned: Store the Decision Log in Append-Only Postgres |
| 04 | Approval mechanism | Planned: Use Retry with an Approval Token |
| 05 | Local model runtime | Planned: Use Ollama for Dev and vLLM in the Cloud |
| 06 | Microsoft access | Planned: Use One Set of Entra Apps per Client (overrides) |
| 07 | Proxy fallback | Planned: Adopt agentgateway, with a Fallback |
| 08 | First cloud | Planned: Run on Azure First |
| 09 | Policy engine, revisited | Planned: Policy Engine |
| 10 | What the decision log stores | Planned: Store Metadata, Not Content, in the Decision Log (extends) |
| 11 | Behaviour when Auro is down | Planned: Behaviour When Auro Is Down |
| 12 | Hook latency budget | Planned: Keep the Hook Under 300 ms, with a Hard Deadline (extends) |
| 13 | Model provider keys | Planned: Use Keyless Access for Azure Models (overrides) |
| 14 | How policies are written | Planned: Write Policies in YAML, Compiled to the Engine |
| 15 | How default policies ship | Later, by 30 Nov |
| 16 | Identity for agents | Later, by 30 Nov |
| 17 | Tenancy | Planned: Run One Deployment per Client |
| 18 | Open source vs ours | Later, by 30 Nov |
| 19 | Upgrades | Later, by 29 Jan |
| 20 | Evidence retention | Later, by 29 Jan |
| 21 | Monitoring Auro itself | Later, by 29 Jan |
