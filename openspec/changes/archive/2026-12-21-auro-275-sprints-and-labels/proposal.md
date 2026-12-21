Tier: T1

# AURO-275: Agents put new tickets in a sprint and module, with area labels

Plane: AURO-275. Author: Thahsan (`thahsan`).

## Problem

Since AURO-198, agents create each ticket's Plan, Amend, Tests and Build sub-tickets, but `guard-plane.sh` blocks every sprint and module write, because Plane Community 1.3.0 returned 404 on the connector's sprint and module lists. People are meant to add each new sub-ticket to its sprint and module by hand, and mostly don't. On 8 Dec, 58 of AURO-200 to AURO-274 were in no sprint, so sprint counts miss most of the work.

Plane has been upgraded. On 8 Dec the connector listed the Auro project's 6 sprints, 13 modules and 22 labels, and a ticket's relations.

While here, agents can't set a ticket's priority, dates or estimate either, so a developer who asks for one still has to do it in Plane. On 17 Dec Thahsan chose to allow those three, only when the developer asks. A ticket's name, description and parent stay out of agents' reach.

Tier T1: agent tooling and docs, with no contract, schema or request-path change. It isn't T0, because it widens what agents may write for the whole team. No scenario it changes is locked, because AURO-198 was T1.

## Non-goals

- Back-filling sub-tickets made before this change. The sync lists each open one in no sprint, and adds it only when the developer asks.
- Labels on the ticket itself, such as its tier label.
- Creating, changing or deleting a sprint, module or label, or taking a ticket out of one.
- Renaming a ticket, or editing its description or parent.
- Recording "blocked by" as a Plane relation instead of a comment.

## Blast radius

- `.claude/hooks/guard-plane.sh` and `.claude/hooks/test-hooks.sh`. Agents never loosen their own guard hooks, so Thahsan makes that edit himself, as for AURO-198.
- `.claude/skills/ticket-sync/SKILL.md`, and a phrase each in `plan-draft`, `plan-review` and `start-feature`. `tests-from-plan` and `self-review` create no sub-ticket, so they don't change.
- ADR-034, and the Plane paragraph in `CONTRIBUTING.md`. `CLAUDE.md` never says agents can't write sprints, so it stays as it is.
- `openspec/specs/ticket-workflow/spec.md`, through this change's delta.
- The Auro project's sprints and modules in Plane, which gain sub-tickets. No Go, Python or console code, contract, schema, image or deploy changes.

No other plan in flight touches these files.
