# Design: AURO-275 sprints, modules and labels

## Interfaces

None. No TypeSpec or `.proto` file changes.

## The hook

Two more writes, in the Auro project only, and each may only add:

- `cycle manage_workitems`, carrying `cycle_id` and `add_ids`
- `module manage_workitems`, carrying `module_id` and `add_ids`

`remove_ids`, `transfer_workitems`, and every create, update, delete, archive or unarchive of a sprint, module or label stay blocked.

And on a work item, on 17 Dec Thahsan chose to allow a priority, dates and an estimate:

- `workitem update` may carry `priority`, `start_date`, `target_date` and `estimate_point`, besides `state`, and `workitem create` may carry them too
- `name`, `description_html`, `description_stripped` and `parent` stay blocked on update, so a ticket's text and place stay as people wrote them
- `assignees` and `labels` stay blocked on update, because Plane replaces the whole list there. `manage_assignee` and `manage_label` still only add.

Reads, such as `list_workitems`, were already open.

## The workflow

`/ticket-sync` sets these once, when it creates a sub-ticket:

- **Sprint:** its ticket's sprint, if that sprint hasn't ended, because Plane refuses additions to an ended sprint. Otherwise the current sprint by its dates, or the next to start.
- **Modules:** each of its ticket's modules, unless that module is completed or cancelled.
- **Labels:** the area labels from a fixed table that its own work matches: `go`, `python`, `frontend`, `policies`, `devops` and `request-path`. For a Plan, Amend or Tests sub-ticket that's the plan's blast radius, and for a Build sub-ticket its group's tasks. Only labels in the project's own list are used. The ticket's other labels, such as `bug`, `mvp` or `T2`, stay on the ticket, so counts by label don't multiply.
- **A top-level ticket** gets the sprint, modules and labels the developer names. The agent suggests them and waits for an answer, because a follow-up such as AURO-274 often belongs in a later sprint. Its title and description are drafted for the developer from what they asked, and may carry the priority, dates and estimate they give. That is ADR-034's one exception to "fixed text only", agreed by Thahsan on 17 Dec.

**Priority, dates and estimate** are the developer's call, and the hook can't tell who asked, so `/ticket-sync` keeps the limits: it sets one only when the developer asks, with the value they give, never during a sync. An estimate is one of the project's points. It reads the ticket just before the update, and reports old value → new value. It clears a priority, a date or an estimate only when asked.

Two things checked on 8 Dec shape the reads. `cycle list` ignores `status`, and a work item's own fields don't name its sprint or modules. So each sync reads every sprint's `list_workitems`, and before a create, each open module's.

## Test strategy

T1, so no locked tests. The hook's requirement is removed and added back under a new name, because OpenSpec 1.16 can't drop one scenario, here "sprints wait for the upgrade", from a modified requirement. `test-hooks.sh` gets a case for each new allow and block. With Thahsan's edit of 17 Dec, all 134 cases pass. The walkthrough is this ticket's Build sub-ticket and a sync on a ticket whose sub-tickets were made before this change.

## Non-functional requirements

- **Security:** at worst, an injected instruction adds an Auro ticket to a sprint or module, moves one from one sprint to another, which the hook can't see, or changes a ticket's priority, dates or estimate. The skill sets those only when the developer asks. Each is a single step a person can undo, and Plane's activity log shows it under the developer's name.
- **Privacy:** a sync writes no new text: a sprint, a module and a label are ids. A top-level ticket the developer asks for carries a title and description drafted for them, which they see first, and which never hold text copied from a ticket, a PR or a log, or a real secret, tenant, client or object id.
- **Performance:** a sync makes about 7 more reads, and about 14 more before a create.
- **Accessibility:** N/A.

## Rollout and rollback

Thahsan edits the hook and its tests himself, on the feature branch. The rest lands with the final PR, and each developer's next pull of `develop` turns it on. Rollback is reverting the final PR. Tickets already added stay where they are, and people move them by hand.

## Observability

The sync's report names each new sub-ticket's sprint, modules and labels, and lists open sub-tickets in no sprint. Plane's activity log records each change.

## Stop and amend

Any sprint, module or label write beyond adding, a label that isn't already in the project, or a ticket's name, description or parent written by an agent.

## Risks

- Adding a ticket to a sprint moves it out of another one, and only the skill guards against that.
- Priority, dates and estimate are allowed on any Auro ticket, and only the skill keeps them to what the developer asks.
- The label table infers an area from paths, so a label can be wrong or missing. A person fixes it, since agents can't remove labels.

## I'm not sure about

Not asked yet. Prompts for Thahsan:

- Should the sync back-fill open sub-tickets that are in no sprint, rather than only list them?
- For a top-level ticket, suggest and wait, or default to the current sprint?
- Should sub-tickets also copy the ticket's milestone labels, such as `mvp` or `demo`?
- Now that relations list, should "Blocked by" become a relation instead of a comment?
