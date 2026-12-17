Tier: T1

# AURO-124: walk Connect on the demo tenant

Plane: AURO-124. Author: Piyal (`piyal`). Reviewer: Thahsan.

## Problem

AURO-76 built Connect's Microsoft 365 Copilot reader, but it has only been walked as a rehearsal, on the test tenant on 15 Nov. Until it runs on the demo tenant, we can't say that the export and the audit join there, or that a labelled file is flagged there. The ticket was held on 17 Nov because the tenant had no Copilot licence or labels. AURO-297 showed on 14 Dec that Maya's licence, audit recording and `Audit.General` now work. On 15 Dec Thahsan found no sensitivity labels and no label policies there, and Maya's Business Premium seat covers labelling by hand, so the walk makes the label it needs.

Tier T1: a walkthrough and doc fixes, with no code, contract, schema or request-path change. No requirement moves here from AURO-76, so there's no spec delta.

## What changes

- The demo tenant gets the label, the fictional files and Connect's laptop setup that the walk needs.
- The walk runs once, and its results go on AURO-124 and in `deviations.md`.
- `docs/data-model.md`'s open point on the Connect join says what the demo tenant showed, and `deploy/entra/README.md` records Auro Connect there.
- Any fix the walk finds in `python/connect/README.md`.

## Non-goals

- Any change to Connect's code. A bug the walk finds gets its own ticket.
- AURO-297's recommendations: change notifications, agent identity and Copilot Studio's app class.
- Connect on UAT or DAE (AURO-126), and Claude's feed (AURO-212).

## Blast radius

| Kind | Touched |
|---|---|
| Docs | `docs/data-model.md`, `deploy/entra/README.md`, and `python/connect/README.md` if the walk finds a fix |
| Demo tenant | One label and its policy, published to Maya only. SharePoint and OneDrive's setting for sensitivity labels, if it's off. Two SharePoint sites, fictional files, and Connect's certificate. Piyal's temporary membership of Information Protection Admins, which Thahsan added on 15 Dec |
| Code, contracts, tables, endpoints, jobs, flags | None |

Clashes:
- AURO-212 (Piyal) edits `python/connect/README.md` and Connect's code, and its final PR isn't open yet.
- AURO-77 (Thahsan) edits `deploy/entra/README.md`, in a section of its own for the hook's app. It also changes the rules for vendor agents, so if it merges before the walk, the walk runs on its rules. Task 2.2 records the commit.
