Tier: T2

# AURO-63: the demo's seeded week

Plane: AURO-63, "DM-002 · Demo agents and seed data". Author: Kishon (`kishon`).

## Problem

The demo on Tue 1 Dec opens and closes on the console's decision log. AURO-65's script, in `demo/northwind/WALKTHROUGH.md`'s "The script", has Priya see "the seeded week of history" in the Frame beat, and the run's new rows "above the seeded week" in the Proof beat. The close narrates Connect over the seeded rows, because the demo tenant has no labels or Copilot licence (AURO-123, Thahsan, 17 Nov). Four gaps stand in the way:

- **No seeded week.** The seed holds five decisions, stamped 2 hours to 15 minutes ago (`seed.sql`, the decisions). Nothing older exists.
- **A reset on 1 Dec would squash any week into one night.** Each seeded decision is stamped `greatest(now() - …, date_trunc('month', now(), 'UTC'))`, so that it lands in a real partition. On 1 Dec that clamp moves every row to after 00:00 UTC. Without the clamp, November's rows would need November's partition. The migration happens to create `decision_2026_11`, but `ensure_partitions` never creates an earlier month, so a reset in any later month would send last month's rows to `decision_default`, which the "seeded rows land in a real partition" scenario forbids. Chamika's comment on the ticket says the same: "A reset on 1 Dec needs last month's partition too."
- **Northwind's data is thin.** `applicant-files` holds the applications, but there's no HR payroll, no case decisions and no staff policies library beyond the one `policy-library` data source.
- **Model Y is in the wrong region.** The seed approves it in `canadacentral`. ADR-010 and ADR-020 put models in Canada East. AURO-7, AURO-62 and AURO-73 each leave the fix to this ticket (DM-002).

Who has it: the people running the 1 Dec demo, and AURO-123's acceptance run on Fri 27 Nov, which resets UAT between two runs. Why now: the freeze is Thu 26 Nov, and AURO-123 can't edit `seed.sql` on the frozen branch.

Tier T2. The seed is spelled out by locked scenarios, AURO-67's partition scenario and AURO-64's console tests, so CLAUDE.md puts it a tier up, and this change adds partition DDL to it.

The ticket's Copilot Studio agent, with its email tool, moved to AURO-133 (Chamika, 17 Nov). The intake assistant moved to its own ticket (the tech lead, 18 Nov), so this change is the seed only.

## Non-goals

- **The intake assistant.** Its own ticket, which the tech lead creates. The seeded week still holds the intake agent's past rows, as seed rows.
- **The Copilot Studio agent.** AURO-133 (Piyal) builds the Applicant helper.
- **The case system's cases and tools.** AURO-117 holds the cases in its MCP server. AURO-107 seeds the tools, their rules and the `case-updates-need-approval` gate. This change adds no tool rows and no rules for the case system.
- **Live Connect.** AURO-124 holds it until after 1 Dec. This change seeds Connect's history and doesn't run Connect.
- **A partition-keeping job.** `docs/data-model.md` describes one, and ADR-027 gives the demo no jobs.
- **Evidence pack generation.** V-003. The seed keeps one ready sample pack.
- **Any TypeSpec or `.proto` change.**

## Blast radius

| Kind | Touched |
|---|---|
| Seed | `demo/northwind/seed.sql`: last month's partition, the seeded week of decisions and interactions, Northwind's data sources, Model Y's region, the evidence pack's period |
| Demo | `demo/northwind/cases.yaml` gains the HR payroll cases. `WALKTHROUGH.md`'s Frame and Proof beats |
| Gateway config | `config/agentgateway/config.yaml`, only if Model Y's region fix needs a target renamed (AURO-8's proposal says the names stay `model-x` and `model-y`) |
| Specs | `demo-environment` gains the seeded week, last month's partition, Model Y's region and Northwind's data. `data-model`'s scenarios hold unchanged |
| Settings | A new `auro.seed_now`, read only by the seed and set only by tests |
| Tables | No schema change. Northwind's data stays registry resources. The seed writes more rows to `decisions.decision`, `connect.interaction`, `registry.resource` and `approvals.*` |
| Migrations | None. The seed creates last month's partition itself |
| Endpoints, jobs, flags | None |

## Other plans

- **AURO-107** (Sabesan, `seed.sql` on its feature branch, not on `develop`). It takes resource ids `5eed0400-…0009` to `…000b` and rule ids `5eed0700-…000f` to `…0013`, and sets the apply's summary to 19 rules. This change takes ids after those, and rebases on it.
- **AURO-117** (Sabesan, #328 and #329). The case system's MCP server, which holds the cases themselves.
- **AURO-133** (Piyal). The Applicant helper, whose hook rows the seeded week includes.
- **AURO-28** (Thahsan). Approvals. The seeded week includes decided approvals, which follow its tables.
- **AURO-132** (Kishon). The approvals inbox, where Jordan approves the Proof beat's retry if the Teams card doesn't work on UAT.
- **AURO-64** (Kishon, on `develop`). Its locked tests want one pending seeded decision, exactly one ready evidence pack, and a gateway decision with a winning rule in the last 30 days.
- **AURO-123** (Kasun). The acceptance run resets UAT. Its stop-and-amend list includes any edit to `seed.sql` on the frozen branch, so this change lands on `develop` first.
- **AURO-76** (Piyal, on `develop`). Its seed test checks the Microsoft identities, labels and resources, which this change keeps.
