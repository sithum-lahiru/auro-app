## ADDED Requirements

### Requirement: A pending reply tells the person they'll hear back

When a `tools/call` is pending and names a person acted for, the reason SHALL hold the decision's reason, then `Auro Approvals will message you when it's decided.`, then `Approval ID: <id>`, in that order, and the `mcp_error`'s `message` SHALL be that same reason. When it names nobody, the reason SHALL be unchanged: the decision's reason, then `Approval ID: <id>`.

Scenarios are locked.

#### Scenario: for Maya

- **WHEN** `Decide` returns pending for `update_case` with approval ID `0b9c6f1e-4d7a-4c3e-9a51-2f8e7d6c5b4a` and reason `Waiting for approval under case-updates-need-approval in the Privacy Act starter.`, for the Applicant helper acting for Maya Chen
- **THEN** the reason is exactly `Waiting for approval under case-updates-need-approval in the Privacy Act starter. Auro Approvals will message you when it's decided. Approval ID: 0b9c6f1e-4d7a-4c3e-9a51-2f8e7d6c5b4a`, and the `mcp_error`'s `message` is the same

#### Scenario: for nobody

- **WHEN** the same pending decision is for the intake agent, acting for nobody
- **THEN** the reason is exactly `Waiting for approval under case-updates-need-approval in the Privacy Act starter. Approval ID: 0b9c6f1e-4d7a-4c3e-9a51-2f8e7d6c5b4a`
