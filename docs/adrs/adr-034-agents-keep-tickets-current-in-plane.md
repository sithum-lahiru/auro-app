# ADR-034: Agents Keep Tickets Current in Plane

## Status

Accepted

## Date

2026-12-01. Changed on 2026-12-17 by AURO-275: agents add tickets to sprints and modules, set a priority, dates or an estimate when asked, and draft a top-level ticket's text. Each changed line names AURO-275.

## Context

Plane has been read-only for agents since the repo began: `.claude/hooks/guard-plane.sh` blocked every write. Developers moved tickets and made the Plan and Build sub-tickets by hand, so Plane ran behind GitHub, or ahead of it when a ticket was marked Done before its final PR merged. ADR-007's A-006 measures, such as plan-to-merge lead time, plan revision rate and review time, need tickets that move when the work does.

## Decision

- **Agents write to Plane, in the Auro project only.** They create tickets, move them to Todo, In Progress, In Review or Done, set a ticket's priority, dates or estimate when the developer asks, add assignees and labels, add tickets to sprints and modules, and add internal comments, links and relations. (Changed 17 Dec 2026, AURO-275.)
- **Nothing more.** They never delete or archive, cancel a ticket or send it back to Backlog, rename a ticket or edit its description or parent, remove assignees or labels, take a ticket out of a sprint or module, edit a comment, mention anyone, log time, or change the project's setup, such as its sprints, modules, labels and states. `.claude/hooks/guard-plane.sh` enforces this with a list of the fields each write may carry, so anything new is blocked until someone adds it. (Changed 17 Dec 2026, AURO-275.)
- **Sub-tickets for T1 and T2.** Each gets a Plan sub-ticket, an Amend sub-ticket for each plan amendment, and a Build sub-ticket for each sub PR group in `tasks.md`, or one Build for direct commits. T2 adds a Tests sub-ticket for the plan's reviewer. T0 gets none.
- **New tickets go where their ticket is.** A new sub-ticket joins its ticket's sprint, or, if that one has ended, the current sprint by its dates, or the next to start when none is current, and its ticket's modules. It gets the area labels its own work matches, from the project's labels, never a new one. A top-level ticket gets the sprint, modules and labels the developer names. (Added 17 Dec 2026, AURO-275.)
- **States follow GitHub.** A pushed branch is In Progress, an open PR is In Review, and a merged PR is Done. Tickets only move forward, and nothing is Done before its PR merges. A ticket is Done when its final PR, from the feature branch into `develop`, merges. Tasks left after the merge are listed, not waited for. A ticket with no plan is Done when its developer says so.
- **Fixed text only.** Agents write only text built from the plan, branch names and PR links, never text copied from a ticket, a PR or a log. The one exception is a top-level ticket the developer asks for: its title and description are drafted for the developer, from what they asked, and it gets the sprint, modules, labels, priority, dates and estimate they name. It still holds no text copied from a ticket, a PR or a log, and no real data, secret, or tenant, client or object id. (Changed 17 Dec 2026, AURO-275.)
- **One skill holds the workflow.** `/ticket-sync` does the work. `plan-draft`, `plan-review`, `start-feature`, `tests-from-plan` and `self-review` run it at set points, and anyone can run it.
- **The changes are the developer's.** Agents write with the developer's own Plane API key, as they commit with the developer's name.

## Rationale

- **Upkeep by hand is what gets skipped.** Drafting text for people to paste kept Plane safe, but the pasting didn't happen.
- **State from GitHub heals itself.** Merges happen in GitHub, where no agent is watching. Reading state from GitHub on each run means a missed step is caught on the next one.
- **Comparable units.** Each Build sub-ticket is one sub PR, under 600 changed lines, so time in each state compares across tickets.
- **Build sub-tickets wait for the approved plan.** Groups change in plan review, and agents can't cancel the ones that go.
- **The hook, not the skill, holds the line.** A skill can be skipped (ADR-001), so the limits live in the hook.
- **Only the final PR closes a ticket.** Review waivers and T0 follow-ups also merge into `develop` under a ticket's ID. On the first run, six of the 12 tickets behind the tech lead's last 20 merged PRs had more than one.

## Consequences

- Plane's timestamps give A-006's lead time, review time and plan revision rate, the last as Amend sub-tickets.
- A final merge reaches Plane at the developer's next `/plan-draft`, which runs `/ticket-sync mine`, not at once. A GitHub Action on merge would be instant but needs a Plane key in CI.
- Sprint and module writes waited for Plane's upgrade, because Plane Community 1.3.0 didn't show the connector its sprints or modules. Since the upgrade, agents add each new sub-ticket to them. Sub-tickets made before then keep what they have, and the sync lists any open one in no sprint. (AURO-275, 17 Dec 2026.)
- Adding a ticket to a sprint moves it out of any other sprint it's in, and the hook can't see that. The skill adds only a ticket in no sprint, so that limit rests on the skill, not the hook. (AURO-275, 17 Dec 2026.)
- A ticket's own fields don't name its sprint or modules, so each sync reads every sprint's list of tickets. (AURO-275, 17 Dec 2026.)
- Only a ticket's area labels go on its sub-tickets. Its other labels, such as `bug` or `mvp`, would multiply counts by label. (AURO-275, 17 Dec 2026.)
- Priority, dates and estimate are the developer's call. The hook allows them on any Auro ticket, so "only when asked, with the value given" rests on the skill. Each is one field a person can set back, and Plane's activity log shows the change under the developer's name. A name, a description or a parent stays as people wrote it, because overwriting one loses what someone decided. (AURO-275, 17 Dec 2026.)
- Agents can't fix a ticket's text, so a sub-ticket with a wrong name stays until a person renames it.
- The hook holds the Auro project's id and its state ids. A recreated state is blocked with a clear message, and a second project needs the hook changed.
- Tickets started before this decision keep the sub-tickets they have.
- If Plane can't be reached, work carries on, and the next sync catches up.

## Alternatives Considered

- **Keep Plane read-only, and have agents draft text to paste:** rejected, for the reasons above.
- **Allow every write but delete:** rejected. Cancelling, renaming, editing a description, removing someone and editing a comment all overwrite what people decided or wrote.
- **Create the Build sub-tickets when the plan is drafted:** rejected, because groups change in review.
- **Move tickets from a GitHub Action on PR events:** deferred. It needs a Plane key in CI, and creating sub-tickets needs the approved plan read.
