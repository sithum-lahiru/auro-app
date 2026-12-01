Tier: T1

# AURO-198: Agents keep Plane tickets current

Plane: AURO-198. Author: Thahsan (`thahsan`).

## Problem

Plane is read-only for agents: `.claude/hooks/guard-plane.sh` blocks every write. People keep each ticket and its Plan and Build sub-tickets up by hand, which is the step that gets skipped, so Plane drifts from GitHub. ADR-007's A-006 measures, such as plan-to-merge lead time, plan revision rate and review time, need tickets that move when the work does, and Sprint 2, which started on 30 Nov, is when the team decides what to keep measuring.

Tier T1: agent tooling and docs only, with no contract, schema or request-path change. It isn't T0, because it widens what agents may do for the whole team.

## Non-goals

- A GitHub Action that moves tickets when a PR merges. It needs a Plane key in CI.
- Reshaping tickets already in flight. They keep the sub-tickets they have.
- Upgrading Plane, which agents need before they can put sub-tickets in a sprint or module. Until then, the hook allows no sprint or module writes.
- Editing a ticket's text, such as its name or description, and time logs, estimates, priorities and dates.
- `review-pr`. It doesn't touch tickets.

## Blast radius

- `.claude/hooks/guard-plane.sh` and `.claude/hooks/test-hooks.sh`.
- `.claude/skills/ticket-sync/SKILL.md`, new.
- One step each in `.claude/skills/` `plan-draft`, `plan-review`, `start-feature`, `tests-from-plan` and `self-review`.
- `docs/adrs/adr-034-agents-keep-tickets-current-in-plane.md`, new, and its row in `docs/adrs/README.md`.
- A paragraph each in `CLAUDE.md` and `CONTRIBUTING.md`.
- The Auro project's tickets in Plane. No Go, Python or console code, contract, schema, image or deploy changes.

No other plan in flight touches these files. AURO-187 edits ADR-003 only, and no other branch takes ADR-034.
