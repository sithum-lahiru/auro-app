## ADDED Requirements

### Requirement: Whether the signed-in person can decide an approval

Every `ApprovalSummary` the API answers SHALL carry `canDecide` for the session's own principal at the request's time: true only when the approval is `pending`, its `expiresAt` is after that time, and the principal is an active person in its pool. Approve and deny SHALL still refuse anyone outside the pool.

Scenarios marked "(unit test)" are the implementer's. The rest are locked.

#### Scenario: someone in the pool

- **WHEN** `jordan.blake` lists pending approvals on the seeded database
- **THEN** scene 4's approval has `canDecide` true

#### Scenario: an admin outside the group

- **WHEN** `maya.chen`, with the `admin` role and not in `finance-leads`, lists pending approvals on the seeded database
- **THEN** scene 4's approval has `canDecide` false

#### Scenario: the actor

- **GIVEN** Maya Chen added to `finance-leads`, and an approval opened through `approvals.Open` with `Approvers` `finance-leads` and `jordan.blake` as the actor
- **WHEN** `jordan.blake` lists pending approvals, and then `maya.chen` does
- **THEN** that approval has `canDecide` false for Jordan and true for Maya

#### Scenario: the person acted for

- **GIVEN** Maya Chen added to `finance-leads`, and an approval opened through `approvals.Open` with `Approvers` `finance-leads`, the intake agent as the actor, acting for `maya.chen`
- **WHEN** `maya.chen` lists pending approvals, and then `jordan.blake` does
- **THEN** that approval has `canDecide` false for Maya and true for Jordan

#### Scenario: a decided approval

- **WHEN** `jordan.blake` approves scene 4's approval, then lists with `status=approved`
- **THEN** the approve response and the listed approval each have `canDecide` false

#### Scenario: pending, past its expiry

- **GIVEN** scene 4's approval, still `pending`, with its `expires_at` set by the test to one minute before now, and no expiry sweep run
- **WHEN** `jordan.blake` lists pending approvals
- **THEN** scene 4's approval is listed as `pending` with `canDecide` false

#### Scenario: a pool member since retired (unit test)

- **GIVEN** scene 4's approval, and `jordan.blake`'s principal then set to `retired`
- **WHEN** `Reader.List` lists pending approvals with a `Viewer` for Jordan's principal
- **THEN** scene 4's approval has `CanDecide` false

#### Scenario: the decision detail

- **WHEN** `jordan.blake`, given the `admin` role for the test, and then `maya.chen` get scene 4's pending decision by id
- **THEN** its `approval` has `canDecide` true for Jordan and false for Maya

#### Scenario: still refused

- **WHEN** `maya.chen` posts `{}` to scene 4's approval's `approve`
- **THEN** the response is 403 with a `Problem` of type `not-an-approver`, and the approval is still pending

#### Scenario: a page of 200 (unit test)

- **GIVEN** 200 pending approvals, opened through `approvals.Open`
- **WHEN** `jordan.blake` lists them with `limit=200`
- **THEN** the registry runs one query for the page, and each item's `canDecide` matches `IsApprover` for it

### Requirement: The approver group on an approval

An `ApprovalSummary` SHALL carry `approverGroup`, a `GroupRef` with the group's `id`, `key` and `displayName`, for the gate's `@approvers` group the approval opened with. An approval opened before AURO-238 SHALL have no `approverGroup`.

Scenarios marked "(unit test)" are the implementer's. The rest are locked.

#### Scenario: the seeded approval

- **WHEN** an approver lists pending approvals on the seeded database
- **THEN** scene 4's approval has `approverGroup` with `key` `finance-leads` and `displayName` `Finance leads`

#### Scenario: opened by the Authorizer

- **GIVEN** an approval opened through `approvals.Open` with `Approvers` `finance-leads`
- **WHEN** an approver lists pending approvals
- **THEN** that approval has `approverGroup` with `key` `finance-leads`

#### Scenario: opened before

- **GIVEN** a pending approval inserted with no `approver_group_id`, with `jordan.blake` in its pool
- **WHEN** `jordan.blake` lists pending approvals
- **THEN** that approval has no `approverGroup` property, and `canDecide` true

#### Scenario: a renamed group (unit test)

- **GIVEN** scene 4's approval, and `finance-leads`' `display_name` then changed to `Finance team`
- **WHEN** an approver lists pending approvals
- **THEN** scene 4's approval's `approverGroup.displayName` is `Finance team`

#### Scenario: in the contract

- **WHEN** `api/jsonschema/ApprovalSummary.json` is read
- **THEN** `canDecide` is a required boolean, `approverGroup` is an optional reference to `GroupRef`, and `GroupRef` requires `id` and `key`
