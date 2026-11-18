## MODIFIED Requirements

### Requirement: Auro's headers never reach a model

The gateway SHALL remove `x-auro-data-classes`, `x-auro-purpose` and `x-auro-approval-token` before a call reaches a provider, after the Authorizer has read them.

#### Scenario: the caller's declarations

- **WHEN** the end-to-end stack's gateway receives an allowed say-hello request for `model-x` carrying `x-auro-data-classes: internal` and `x-auro-purpose: case_intake`
- **THEN** the stub upstream received neither header

#### Scenario: an approval token, before approvals exist

- **WHEN** the end-to-end stack's gateway receives the say-hello request with a valid token and `x-auro-approval-token: token-canary-5e1d`
- **THEN** it returns HTTP 403 with `error.code` `approval_invalid`, and the stub upstream receives no request
