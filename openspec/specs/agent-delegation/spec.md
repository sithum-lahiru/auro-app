# agent-delegation Specification

## Purpose
What holds end to end when an agent acts for a person through the gateway, on the model route and the MCP route (AURO-20, ADR-035): the agent is refused what the person may not do, the person doesn't lend the agent their rights, only the person's delegated token names them, never a header, a body or a tool's arguments, and the person must be registered as a person. The gateway, the Authorizer and the evaluator already did this; the locked suite `tests/acceptance/auro-20-agent-delegation` proves it.

## Requirements

### Requirement: An agent is refused what the person it acts for may not do

With a person acted for, the gateway SHALL let a model call or an MCP tool call through only when both the agent and the person are allowed it. When the person is refused, the call SHALL be refused, and its decision row SHALL name the agent, the person and the rule that refused the person.

AURO-20's design.md, in its test strategy, defines "the end-to-end stack", "a valid token", "a person's token", "the delegation test pack" and "the say-hello request". Every scenario in this spec is locked.

#### Scenario: the model route

- **WHEN** the end-to-end stack's gateway receives the say-hello request for `model-x` with a person's token for `priya.nair`
- **THEN** it returns HTTP 403 with `error.type` `auro_denied` and `error.code` `forbidden`, and the stub upstream receives no request
- **AND** within 5 seconds `decisions.decision` holds that call's row, with `actor_id` the principal keyed `intake-agent`, `on_behalf_of_id` the principal keyed `priya.nair`, `result` `deny`, `reason_code` `forbidden`, and `winning_rule_id` the rule keyed `test-priya-no-model-x`

#### Scenario: the same call for someone who may

- **WHEN** it receives the same request with a person's token for `maya.chen`
- **THEN** it returns HTTP 200, and the stub upstream receives the request
- **AND** within 5 seconds that call's row has `actor_id` the principal keyed `intake-agent`, `on_behalf_of_id` the principal keyed `maya.chen` and `result` `allow`

#### Scenario: the MCP route

- **WHEN** the end-to-end stack receives `tools/call` for `search_cases` with arguments `{"query": "A-1042"}` and a person's token for `priya.nair`
- **THEN** the result is an error whose text names `test-priya-no-search`, and the stub case system receives no `tools/call`
- **AND** within 5 seconds that call's row has `actor_id` the principal keyed `intake-agent`, `on_behalf_of_id` the principal keyed `priya.nair`, `result` `deny`, and `winning_rule_id` the rule keyed `test-priya-no-search`

#### Scenario: the MCP route for someone who may

- **WHEN** it receives the same call with a person's token for `maya.chen`
- **THEN** the stub case system receives the `tools/call`, and that call's row has `on_behalf_of_id` the principal keyed `maya.chen` and `result` `allow`

### Requirement: A person doesn't lend an agent their rights

With a person acted for, an agent SHALL still be refused what it may not do itself, even when the person may. An approval for a call the agent made for a person SHALL never let the agent make that call alone.

#### Scenario: a vendor agent calls a model for Maya

- **WHEN** the end-to-end stack's gateway receives the say-hello request for `model-x` with a person's token for `maya.chen` whose `azp` is `applicant-helper`, the subject the seed gives the Applicant helper
- **THEN** it returns HTTP 403 with `error.code` `no_permit`, and the stub upstream receives no request
- **AND** within 5 seconds that call's row has `actor_id` the principal keyed `applicant-helper`, `on_behalf_of_id` the principal keyed `maya.chen`, `result` `deny` and `reason_code` `no_permit`

#### Scenario: an approval for Maya doesn't let the agent act alone

- **GIVEN** the end-to-end stack has held `tools/call` for `update_case` with arguments `{"case_id": "A-1042", "note": "Rent supplement approved"}` and a person's token for `maya.chen` as `pending`, and that call's approval is approved with a live token, as AURO-30's suite approves one
- **WHEN** it receives the same `tools/call` with a valid token and `x-auro-approval-token` set to that approval's id
- **THEN** the result is an error, the stub case system receives no `tools/call`, and the approval's token is unused
- **AND** within 5 seconds that call's row has `actor_id` the principal keyed `intake-agent`, a null `on_behalf_of_id`, `result` `deny` and `reason_code` `approval_invalid`
- **AND WHEN** it then receives the same retry with a person's token for `maya.chen`
- **THEN** the stub case system receives the `tools/call`, and that call's row has `on_behalf_of_id` the principal keyed `maya.chen` and `result` `allow`

### Requirement: Only the token names the person

The gateway SHALL take the person an agent acts for only from the token. No header, body field or MCP `_meta` value SHALL add a person, remove one or swap one for another.

#### Scenario: a person named only in headers and the body

- **WHEN** the end-to-end stack's gateway receives the say-hello request for `model-x` with a valid token, the headers `x-auro-on-behalf-of: maya.chen` and `x-auro-person: a0000000-0000-4000-8000-000000000001`, and a body whose `user` is `a0000000-0000-4000-8000-000000000001`
- **THEN** within 5 seconds that call's row has `actor_id` the principal keyed `intake-agent` and a null `on_behalf_of_id`

#### Scenario: a header names someone else

- **WHEN** it receives the say-hello request for `model-x` with a person's token for `priya.nair` and the header `x-auro-on-behalf-of: maya.chen`
- **THEN** it returns HTTP 403 with `error.code` `forbidden`, and that call's row has `on_behalf_of_id` the principal keyed `priya.nair` and `winning_rule_id` the rule keyed `test-priya-no-model-x`

#### Scenario: a person named in an MCP call's `_meta`

- **WHEN** the end-to-end stack receives `tools/call` for `search_cases` with arguments `{"query": "A-1042"}`, `_meta` `{"onBehalfOf": "priya.nair"}`, the header `x-auro-on-behalf-of: priya.nair`, and a valid token
- **THEN** the stub case system receives the `tools/call`, and that call's row has a null `on_behalf_of_id` and `result` `allow`

### Requirement: An agent can't act for a person Auro doesn't know

A person's token whose person isn't registered as a `person` SHALL be refused as `unknown_principal` before any rule, even when the agent may act alone. That includes a subject registered as an agent.

#### Scenario: an unregistered person

- **WHEN** the end-to-end stack's gateway receives the say-hello request for `model-x` with a valid token that also carries `sid` and has `sub` `a0000000-0000-4000-8000-0000000000ff`, which the seed gives no one
- **THEN** it returns HTTP 403 with `error.code` `unknown_principal`, and the stub upstream receives no request
- **AND** within 5 seconds that call's row has `actor_id` the principal keyed `intake-agent`, `result` `deny`, `reason_code` `unknown_principal` and a null `winning_rule_id`

#### Scenario: a person's token naming an agent

- **WHEN** it receives the say-hello request for `model-x` with a valid token that also carries `sid` and has `sub` `applicant-helper`, the subject the seed gives the Applicant helper, a `vendor_agent`
- **THEN** it returns HTTP 403 with `error.code` `unknown_principal`, and the stub upstream receives no request
- **AND** within 5 seconds that call's row has `actor_id` the principal keyed `intake-agent`, `result` `deny`, `reason_code` `unknown_principal` and a null `winning_rule_id`
