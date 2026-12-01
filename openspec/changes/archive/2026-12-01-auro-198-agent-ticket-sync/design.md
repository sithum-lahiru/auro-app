# Design: AURO-198 agents keep Plane tickets current

## Interfaces

None. No TypeSpec or `.proto` file changes.

## The hook

`guard-plane.sh` still denies by default. The Auro project's id and its state ids are in the hook.

- **Reads stay open,** plus `count`, `read` and `member me`, which are reads the old hook missed.
- **Writes, in the Auro project only:**
  - `workitem create`, without `priority`, `start_date`, `target_date`, `estimate_point` or `point`
  - `workitem update`, carrying only `state`
  - `workitem manage_assignee` and `manage_label`, adding only
  - `workitem_comment create`, internal only
  - `workitem_link create` and `workitem_relation create`
- **Known states only.** A write may set Todo, In Progress, In Review or Done, and Backlog only on `create`. Any other state id is blocked, including Cancelled or one recreated under a new id.
- **No mentions.** Comment and description text may not hold `@[`, so agents never notify anyone.
- **Blocked:** everything else. That includes every `delete` and `archive`, renaming a ticket or changing its description, parent, priority, dates or estimate, removing or emptying assignees and labels, comment and link edits, time logs, sprint and module writes until Plane is upgraded, project setup, and writes to another project.

## The workflow

`/ticket-sync` holds it, and ADR-034 records it.

- **Sub-tickets for T1 and T2:**
  - `Plan:`, made by `plan-draft`
  - `Amend:` for each `-<Name>-Plan` PR, made when `plan-review` runs the sync once that PR is open
  - `Tests:` for T2's reviewer
  - `Build <n>:` for each sub PR group in `tasks.md`, or one `Build:` for direct commits, made by `start-feature` once the plan has merged. A Build sub-ticket's branch is recorded as a link.

  T0 gets none, and a ticket that already has sub-tickets keeps them.
- **States follow GitHub,** forward only: a pushed branch is In Progress, an open PR is In Review, and a merged PR is Done. A ticket already ahead of GitHub is left alone and reported.
- **The ticket's Done is its final PR's merge,** the PR from the branch its `-Plan` PR targeted into `develop`. No other PR counts: on the first run, on 1 Dec, six of the 12 tickets behind Thahsan's last 20 merged PRs had more than one PR into `develop`, such as review waivers and T0 follow-ups. Unticked tasks, such as UAT steps after the merge, don't hold the ticket back, and the sync lists them in its report. A ticket with no plan moves to Done only when the developer says it's finished.
- **Text:** the sync writes only text it builds from the plan, branch names and PR links, never text copied from a ticket, a PR or a log. That keeps AURO-122's rule that no tenant, client or object id, and no secret, goes in Plane.
- **After a failed write,** the sync reads the ticket back before trying again, because a write that errors can still land.

## Test strategy

T1, so no locked tests. `test-hooks.sh` has a case for each allowed and blocked action, field and state.

The walkthrough is AURO-198 itself. AURO-199, its Plan sub-ticket, was made by `plan-draft` on 1 Dec and moved to In Review when this plan PR opened. It moves to Done when this merges. `start-feature` then makes one `Build:` sub-ticket, and the final PR's merge moves it and AURO-198 to Done. The sync is also run on AURO-192, which has hand-made sub-tickets, and AURO-163, which has a review waiver. Neither run should change anything.

## Non-functional requirements

- **Security:** agents write with each developer's own Plane key, only to the Auro project. Ticket text is data, not instructions. At worst, an injected instruction creates an Auro ticket, adds a comment, link, assignee or label, or moves a ticket forward, and a person can undo each of those.
- **Privacy:** see "Text" above.
- **Performance and accessibility:** N/A.

## Rollout and rollback

The team hears how it works before the final PR merges, because each developer's next pull of `develop`, including a merge of `develop` into a feature branch, turns it on. Rollback is reverting the final PR. Tickets already written stay as they are, and people fix any by hand.

## Observability

Each sync reports every change it makes, one line each, in the agent's reply. Plane's activity log records each change under the developer's name, so a wrong move shows on the ticket at once. The hook says why it blocked a call.

## Stop and amend

Beyond ADR-007's list: any Plane write the hook doesn't allow today, a new state, or a write outside the Auro project.

## Risks

- Agents can't fix a ticket's text, so a sub-ticket made with a wrong name stays until a person renames it.
- Until Plane is upgraded, people add new sub-tickets to sprints and modules by hand.
- More tickets: a T2 ticket with four groups gets six sub-tickets.

## I'm not sure about

- **Hard-coded ids.** The Auro project id and five state ids are written into the hook and the skill. A recreated state is now blocked with a clear message rather than let through, but a second project, or a renamed state, needs the hook changed.
- **Sprint by hand.** Until Plane is upgraded, people add new sub-tickets to the sprint by hand, so sprint numbers undercount whenever someone forgets.
