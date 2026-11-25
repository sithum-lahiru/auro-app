# tool-access Specification

## Purpose
Which MCP tools an agent sees and calls through the gateway (AURO-25, ADR-009, ADR-018, ADR-031): agentgateway's ExtMCP contract vendored and generated; a `tools/list` result filtered per agent and person through `Preview`, which records nothing, keeping the tools a rule allows, gates or forbids outright; each `tools/call` decided and recorded through `Decide`, with only an allow passing and every other answer refused with a plain reason; and the agent and the person read from the four values the gateway passes, as AURO-18 reads them, with a missing one refused and logged.

## Requirements

### Requirement: The ExtMCP contract is vendored and generated

`third_party/agentgateway/ext_mcp.proto` SHALL be a verbatim copy of agentgateway's file. `third_party/agentgateway/README.md` SHALL record its release, commit and sha256, and `make generate` SHALL produce `internal/generated/extmcppb` from it.

Scenarios marked "(unit test)" are the implementer's, as what they call doesn't exist when locked tests are vetted (design.md, "Test strategy"). `check-generated` covers "the generated code is current". The rest are locked.

#### Scenario: the copy matches its recorded hash

- **WHEN** the sha256 of `third_party/agentgateway/ext_mcp.proto` is computed
- **THEN** it equals `4ba750cca44e9ba68de2ad04e6d507b67f44b1728f09840b78d9e32f3f563584`, the sha256 pinned in design.md, and `third_party/agentgateway/README.md` records the same value

#### Scenario: the generated code is current (unit test)

- **WHEN** `make generate` runs on a clean checkout
- **THEN** `git diff --exit-code internal/generated/` exits 0

#### Scenario: only the adapter imports the contract

- **WHEN** `go list -deps` runs for every package under `internal/` except `internal/extmcp` and `internal/generated/extmcppb`
- **THEN** none of them depends on `internal/generated/extmcppb`
- **AND** `internal/extmcp` does depend on `internal/generated/extmcppb`

### Requirement: A tool list holds only the tools the agent may see

`CheckResponse` for `tools/list` SHALL return a `mutated` result holding only the tools the Decider's `Preview` allows, marks pending, or denies with reason code `forbidden`, for the agent and the person acted for if any in `metadata_context`, in their original order, with every other field unchanged. It SHALL never call `Decide`.

#### Scenario: some tools are permitted (unit test)

- **WHEN** `Preview` allows `search_cases` and denies `update_case` with reason code `no_permit` for agent `https://idp.northwind.example` / `intake-agent`, and a `tools/list` result from target `case-system` holds both, plus `nextCursor` `page-2`
- **THEN** the mutated result holds only `search_cases`, with its description and input schema unchanged, and `nextCursor` `page-2`

#### Scenario: Preview is asked with the tool and the agent (unit test)

- **WHEN** a `tools/list` result from target `case-system` holds `search_cases`
- **THEN** `Preview` receives entry point `gateway`, kind `decision`, identification `signed`, action `call`, a `tool` resource with connector `case-system` and name `search_cases`, and an `agent` actor from `auro_issuer` and `auro_subject`

#### Scenario: a tool that needs approval is listed (unit test)

- **WHEN** `Preview` returns pending for `update_case` for the intake agent, and a `tools/list` result from target `case-system` holds it
- **THEN** the mutated result holds `update_case`

#### Scenario: a forbidden tool is listed (unit test)

- **WHEN** `Preview` allows `search_cases` and denies `send_case_file` with reason code `forbidden` for the intake agent, and a `tools/list` result from target `case-system` holds both
- **THEN** the mutated result holds `search_cases` and `send_case_file`, in that order

#### Scenario: an unknown tool is hidden (unit test)

- **WHEN** `Preview` allows `search_cases` and denies `export_cases` with reason code `unknown_resource` for the intake agent, and a `tools/list` result from target `case-system` holds both
- **THEN** the mutated result holds only `search_cases`

#### Scenario: listing never decides (unit test)

- **WHEN** a `tools/list` result is filtered, whatever `Preview` returns
- **THEN** `Decide` is never called

#### Scenario: no actor (unit test)

- **WHEN** `metadata_context` holds `auro_subject` `""`
- **THEN** the mutated result holds no tools, and the fake Authorizer receives no valid request

#### Scenario: an agent acting for a person (unit test)

- **WHEN** `metadata_context` holds `auro_obo_issuer` `https://idp.northwind.example` and `auro_obo_subject` `caseworker-17`, and a `tools/list` result from target `case-system` holds `search_cases`
- **THEN** `Preview`'s request carries that person, of type `person`, as `OnBehalfOf`, beside the agent

#### Scenario: a half-filled person acted for (unit test)

- **WHEN** `metadata_context` holds `auro_obo_subject` `caseworker-17` and `auro_obo_issuer` `""`
- **THEN** the mutated result holds no tools, and the fake Authorizer receives no valid request

#### Scenario: Preview fails for one tool (unit test)

- **WHEN** `Preview` returns an error for `update_case` and allows `search_cases`
- **THEN** the mutated result holds only `search_cases`

#### Scenario: an ambiguous target (unit test)

- **WHEN** `service_names` holds `case-system` and `applicant-files`
- **THEN** the mutated result holds no tools

#### Scenario: a malformed result (unit test)

- **WHEN** `mcp_response` isn't valid JSON
- **THEN** the call returns `error` with code `INVALID`

### Requirement: A tool call is decided, and a call the agent may not make is refused with a plain reason

`CheckRequest` for `tools/call` SHALL ask the Decider's `Decide` and return `pass` only when it allows the named tool for the agent, and the person acted for if any. Otherwise it SHALL return `error` with code `PERMISSION_DENIED` and a reason. A pending decision's reason SHALL carry its approval ID.

#### Scenario: a permitted call (unit test)

- **WHEN** `Decide` allows `search_cases` for the agent, and `mcp_request` names `search_cases`
- **THEN** the result is `pass`

#### Scenario: a forbidden call (unit test)

- **WHEN** `Decide` denies `update_case` with reason `Blocked by agent-registration: this agent may only read the case system.`
- **THEN** the result is `error` with code `PERMISSION_DENIED` and that reason

#### Scenario: a call that needs approval (unit test)

- **WHEN** `Decide` returns pending for `update_case` with approval ID `0b9c6f1e-4d7a-4c3e-9a51-2f8e7d6c5b4a` and reason `Waiting for approval under case-updates-need-approval in the Privacy Act starter.`
- **THEN** the result is `error` with code `PERMISSION_DENIED`, a reason that holds that reason and `Approval ID: 0b9c6f1e-4d7a-4c3e-9a51-2f8e7d6c5b4a`, and an `mcp_error` with code `-32001`, that reason as its `message`, and `data` holding `code` `pending` and that `approval_id`

#### Scenario: a retry carries its approval token (unit test)

- **WHEN** `metadata_context` holds `auro_approval_token` `apt-example-token`, and `mcp_request` names `update_case`
- **THEN** `Decide`'s request holds approval token `apt-example-token`

#### Scenario: an allowed call drops the approval token header (unit test)

- **WHEN** `Decide` allows a call whose `metadata_context` holds `auro_approval_token`
- **THEN** the result is `pass`, with a `header_mutation` that removes `x-auro-approval-token`

#### Scenario: the approval token is never returned (unit test)

- **WHEN** a call with `auro_approval_token` `apt-example-token` is allowed, denied or pending
- **THEN** no reason or `mcp_error` holds `apt-example-token`

#### Scenario: a hidden tool called by name (unit test)

- **WHEN** a client calls `update_case`, which the same agent's `tools/list` left out
- **THEN** the result is `error` with code `PERMISSION_DENIED`

#### Scenario: no actor on a call (unit test)

- **WHEN** `metadata_context` holds `auro_issuer` `""`
- **THEN** the result is `error` with code `PERMISSION_DENIED`, and the fake Authorizer receives no valid request

#### Scenario: Decide fails on a call (unit test)

- **WHEN** `Decide` returns an error
- **THEN** the result is `error` with code `PERMISSION_DENIED`

#### Scenario: a half-filled person acted for on a call (unit test)

- **WHEN** `metadata_context` holds `auro_obo_issuer` `https://idp.northwind.example` and `auro_obo_subject` `""`
- **THEN** the result is `error` with code `PERMISSION_DENIED`, and the fake Authorizer receives no valid request

#### Scenario: an ambiguous target on a call (unit test)

- **WHEN** `CheckRequest` for `tools/call` has no `service_names`
- **THEN** the result is `error` with code `PERMISSION_DENIED`, and the fake Authorizer receives no valid request

#### Scenario: arguments never reach the Decider (unit test)

- **WHEN** `mcp_request` names `search_cases` with arguments `{"applicant": "Jordan Example"}`, from an agent whose `auro_obo_issuer` and `auro_obo_subject` are both `""`, with no approval token
- **THEN** `Decide`'s request holds only the fields "Preview is asked with the tool and the agent" lists, with a nil `OnBehalfOf` and an empty approval token

#### Scenario: a malformed call (unit test)

- **WHEN** `mcp_request` has no `name`
- **THEN** the result is `error` with code `INVALID`

### Requirement: The agent and the person come from four values, read as AURO-18 reads them

Both calls SHALL read the actor from `auro_issuer` and `auro_subject`, and the person acted for from `auro_obo_issuer` and `auro_obo_subject`, in `metadata_context`. Two empty person values SHALL mean no person.

A scenario in this spec that doesn't name a key has `auro_issuer` `https://idp.northwind.example`, `auro_subject` `intake-agent`, and both person values `""`.

#### Scenario: no person is two empty strings on a list (unit test)

- **WHEN** `metadata_context` holds `auro_issuer` `https://idp.northwind.example`, `auro_subject` `intake-agent`, and `auro_obo_issuer` and `auro_obo_subject` both `""`, and `Preview` allows `search_cases`
- **THEN** the mutated result holds `search_cases`, and `Preview`'s request has a nil `OnBehalfOf`

#### Scenario: no person is two empty strings on a call (unit test)

- **WHEN** the same `metadata_context`, and `Decide` allows `search_cases`, and `mcp_request` names `search_cases`
- **THEN** the result is `pass`, and `Decide`'s request has a nil `OnBehalfOf`

### Requirement: A missing identity value is refused and logged

If any of the four identity values is absent or isn't a string, the service SHALL ask nothing, hide every tool from a list, refuse a call, and log one `extmcp.refused` line at WARN naming the method and the keys, never a value.

#### Scenario: a missing value on a list (unit test)

- **WHEN** `metadata_context` holds `auro_issuer`, `auro_subject` and `auro_obo_subject` `""`, and no `auro_obo_issuer`
- **THEN** the mutated result holds no tools, `Preview` is never called, and a log capture holds one WARN `extmcp.refused` line naming `tools/list` and `auro_obo_issuer`, with no value

#### Scenario: a missing value on a call (unit test)

- **WHEN** `metadata_context` holds `auro_issuer`, `auro_subject` and `auro_obo_issuer` `""`, and no `auro_obo_subject`
- **THEN** the result is `error` with code `PERMISSION_DENIED`, `Decide` is never called, and a log capture holds one WARN `extmcp.refused` line naming `tools/call` and `auro_obo_subject`, with no value

#### Scenario: a value that isn't a string (unit test)

- **WHEN** `metadata_context` holds `auro_subject` as the number `17`, and the other three as strings, once on a `tools/list` and once on a `tools/call`
- **THEN** the list holds no tools and the call is `error` with code `PERMISSION_DENIED`, neither `Preview` nor `Decide` is called, and each logs a WARN `extmcp.refused` line naming `auro_subject`, without `17`

### Requirement: Only the two configured methods are handled

The service SHALL return `error` with code `INVALID` for any method other than `tools/list` in `CheckResponse` and `tools/call` in `CheckRequest`.

#### Scenario: an unexpected method (unit test)

- **WHEN** `CheckRequest` receives method `resources/read`
- **THEN** the result is `error` with code `INVALID`

### Requirement: A pending reply tells the person they'll hear back

When a `tools/call` is pending and names a person acted for, the reason SHALL hold the decision's reason, then `Auro Approvals will message you when it's decided.`, then `Approval ID: <id>`, in that order, and the `mcp_error`'s `message` SHALL be that same reason. When it names nobody, the reason SHALL be unchanged: the decision's reason, then `Approval ID: <id>`.

Scenarios are locked.

#### Scenario: for Maya

- **WHEN** `Decide` returns pending for `update_case` with approval ID `0b9c6f1e-4d7a-4c3e-9a51-2f8e7d6c5b4a` and reason `Waiting for approval under case-updates-need-approval in the Privacy Act starter.`, for the Applicant helper acting for Maya Chen
- **THEN** the reason is exactly `Waiting for approval under case-updates-need-approval in the Privacy Act starter. Auro Approvals will message you when it's decided. Approval ID: 0b9c6f1e-4d7a-4c3e-9a51-2f8e7d6c5b4a`, and the `mcp_error`'s `message` is the same

#### Scenario: for nobody

- **WHEN** the same pending decision is for the intake agent, acting for nobody
- **THEN** the reason is exactly `Waiting for approval under case-updates-need-approval in the Privacy Act starter. Approval ID: 0b9c6f1e-4d7a-4c3e-9a51-2f8e7d6c5b4a`
