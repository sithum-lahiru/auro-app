# demo-environment Specification

## Purpose

What UAT guarantees for the 1 December demo (AURO-62, ADR-003, ADR-010, ADR-012, ADR-013, ADR-020): one Azure VM in Canada Central on Coolify, where people sign in through the demo tenant's Entra with no secret and as their seeded principal, models are keyless Standard deployments in Canada East, and a reset gives the demo its starting state.

The "(walkthrough)" scenarios need the Auro UAT subscription, so people run them on UAT from `demo/northwind/WALKTHROUGH.md`, AURO-123 first, once it stands UAT up. Those marked "(unit test)" are unit tests, neither locked nor run on UAT. The others are locked. The checks that can only run in the demo's last week, the public addresses and the acceptance run, are in the walkthrough too.

## Requirements

### Requirement: The Azure side is code

UAT's Azure resources SHALL be declared in `deploy/tofu/uat/` and applied by a person, never by CI. The repo SHALL hold no subscription ID, tenant ID, object ID, key or private key for them.

#### Scenario: nothing has drifted (walkthrough)

- **WHEN** `tofu plan` runs in `deploy/tofu/uat/` against the applied UAT
- **THEN** it reports no changes

#### Scenario: nothing environment-specific is committed

- **WHEN** `git ls-files deploy/tofu` is listed and the files are searched for GUIDs and private keys
- **THEN** there is no `*.tfvars` file other than `uat.tfvars.example`, no state file, and no GUID or private key outside the fictional placeholders in that example

#### Scenario: the network (walkthrough)

- **WHEN** the VM's network security group rules are listed
- **THEN** inbound traffic is allowed only on 80 and 443 from anywhere and on 22 from the sources in the `ssh_sources` variable, and Postgres's port is not open

### Requirement: People sign in to UAT through Entra with no secret

UAT's console SHALL sign people in through the demo tenant's Auro console app, which SHALL hold no client secret and SHALL let in only people assigned an app role.

#### Scenario: an assigned person (walkthrough)

- **WHEN** the demo tenant's Northwind admin account opens UAT's console address
- **THEN** the browser goes to `login.microsoftonline.com` for the demo tenant and back to the console, and `/api/v1/me` reports that person's seeded principal, their name and the role `admin`

#### Scenario: no role, no sign-in (walkthrough)

- **WHEN** a demo tenant account with no app role assignment opens UAT's console address
- **THEN** Entra refuses the sign-in, the registry's callback is never reached, and neither `auth.session` nor `registry.principal` gains a row

#### Scenario: the console app holds no secret (walkthrough)

- **WHEN** Microsoft Graph reads the console app's `passwordCredentials`, `keyCredentials` and `federatedIdentityCredentials`
- **THEN** the first two are empty, and there is one federated credential whose subject is the console identity's principal ID and whose audience is `api://AzureADTokenExchange`

#### Scenario: sign-out (walkthrough)

- **WHEN** a signed-in person signs out of UAT's console
- **THEN** their `auth.session` row is gone, and the browser passes through Entra's sign-out and lands back on the console's address

### Requirement: Models are keyless Standard deployments in Canada East

UAT's Azure OpenAI models SHALL be `gpt-4.1-mini` 2025-04-14 and `gpt-4o` 2024-11-20 as Standard deployments on an Azure OpenAI account in Canada East with local auth off, reachable only with the gateway identity's Entra token. Model C, the one model outside Azure and outside Canada, is Claude through Anthropic's API, under ADR-036 and "Model C is Claude, for internal and public data only".

#### Scenario: the deployments (walkthrough)

- **WHEN** the account's deployments are listed
- **THEN** there are exactly two, `gpt-4.1-mini` at version 2025-04-14 and `gpt-4o` at 2024-11-20, both with the SKU `Standard`, the account's location is `canadaeast`, and `disableLocalAuth` is true

#### Scenario: the gateway identity calls a model (walkthrough)

- **WHEN** a shell on the VM gets a token for `https://cognitiveservices.azure.com` as the gateway identity, and calls `gpt-4.1-mini`'s chat completions with the prompt "Say hello to Northwind Housing Agency"
- **THEN** the answer is 200 with a completion

#### Scenario: a key doesn't work (walkthrough)

- **WHEN** the same call is made with an `api-key` header instead of a token
- **THEN** it is refused with 401 or 403

#### Scenario: the console identity has no model access (walkthrough)

- **WHEN** the same call is made with the console identity's token
- **THEN** it is refused with 401 or 403

### Requirement: Each Northwind person is one principal on UAT

On UAT, a Northwind person's Entra sign-in SHALL resolve to that person's seeded principal, with the seed's groups.

#### Scenario: the seed's groups apply to Entra sign-ins (walkthrough)

- **WHEN** the demo tenant's Northwind approver account signs in to UAT's console
- **THEN** their session's principal is Jordan Blake's, and that principal is in the `finance-leads` group

### Requirement: The reset gives the demo its starting state

`scripts/uat-reset.sh` SHALL rebuild UAT's `auro` database from the migrations and the Northwind seed with UAT's settings, SHALL give the seed the two agents' Entra client IDs when its values file holds both, SHALL refuse a file that holds one, or one that isn't a lower-case GUID, SHALL leave the evidence volume alone, and SHALL refuse to touch a server not marked as UAT's, by a marker the reset never drops.

#### Scenario: a reset (walkthrough)

- **WHEN** a person runs `scripts/uat-reset.sh` against UAT and types `uat` at its prompt
- **THEN** the `auro` database is rebuilt, each table the seed writes has the row count a fresh seed gives with the same settings, `auth.session` is empty, every Auro service reports healthy, and the sample evidence pack still downloads from the console

#### Scenario: not UAT

- **WHEN** the script runs against a server whose `postgres` database doesn't have `auro.environment` set to `uat`
- **THEN** it exits non-zero naming the database and the setting, before stopping or dropping anything

#### Scenario: a reset that stopped halfway

- **WHEN** a previous reset stopped after dropping the `auro` database, and the script runs again with `uat` typed at its prompt
- **THEN** the guard passes, and the script creates and seeds `auro` as in a full reset

#### Scenario: no confirmation

- **WHEN** the person types anything but `uat` at the prompt
- **THEN** the script exits non-zero and changes nothing

#### Scenario: no tenant value in sight

- **WHEN** the script runs
- **THEN** no tenant ID or object ID appears in its command line, its output, or the shell history it leaves

#### Scenario: the agents' client IDs

- **WHEN** the values file also holds `AURO_SEED_INTAKE_AGENT_CLIENT_ID` and `AURO_SEED_APPLICANT_HELPER_CLIENT_ID`, and the script runs with `uat` typed at its prompt
- **THEN** the SQL it sends before the seed sets `auro.seed_intake_agent_client_id` and `auro.seed_applicant_helper_client_id` to those values, and neither value is in the script's command lines or output

#### Scenario: without the agents' client IDs

- **WHEN** the values file holds only the other four settings, and the script runs with `uat` typed at its prompt
- **THEN** before it stops or drops anything, its output holds a line naming `AURO_SEED_INTAKE_AGENT_CLIENT_ID`, `AURO_SEED_APPLICANT_HELPER_CLIENT_ID` and `unknown_principal`, and the SQL it sends before the seed sets neither `auro.seed_intake_agent_client_id` nor `auro.seed_applicant_helper_client_id`

#### Scenario: only one agent's client ID

- **WHEN** the values file holds the other four settings and `AURO_SEED_INTAKE_AGENT_CLIENT_ID` but not `AURO_SEED_APPLICANT_HELPER_CLIENT_ID`, or the other way round, and the script runs with `uat` typed at its prompt
- **THEN** it exits non-zero naming the missing setting, before stopping or dropping anything

#### Scenario: a client ID that isn't a GUID

- **WHEN** the values file holds both agents' settings, and one of them is a GUID in quotes, then, in another run, a GUID in upper case
- **THEN** the script exits non-zero naming that setting, before stopping or dropping anything, and its output doesn't hold the value

### Requirement: The seed holds a week of history on any date

The Northwind seed SHALL hold at least 6 days of decision history before its newest row, on any date it runs, with every row in a real monthly partition and holding metadata only (ADR-022).

#### Scenario: a reset on the demo's day

- **WHEN** the seed runs on an empty migrated database with `auro.seed_now` set to 2026-12-01T00:30:00Z
- **THEN** the oldest seeded decision is at or before 2026-11-25T00:30:00Z, and `decisions.decision_default` is empty

#### Scenario: a reset in a month the migration didn't create

- **WHEN** the seed runs on an empty migrated database with `auro.seed_now` set to 2027-06-03T09:00:00Z
- **THEN** `decisions.decision_2027_05` and `decisions.decision_2027_06` exist, they hold the seeded rows dated in May and June, and `decisions.decision_default` is empty

#### Scenario: the order follows time

- **WHEN** the seeded decisions are read in `seq` order
- **THEN** their `at` values never decrease

#### Scenario: one pending decision and one pack

- **WHEN** the seed has run
- **THEN** exactly one `approvals.approval` is `pending`, every other decision with `result = 'pending'` links to an approval that is `approved` or `denied`, and exactly one `evidence.pack` is `ready`, with a period that covers the oldest seeded decision

#### Scenario: a partition the seed adds behaves like the others

- **WHEN** the seed has run with `auro.seed_now` set to 2027-06-03T09:00:00Z, and `auro_migrate` updates a seeded row in `decisions.decision_2027_05`
- **THEN** the update fails on the append-only trigger, and the partition has the same columns, indexes and constraints as one `decisions.ensure_partitions` adds

#### Scenario: the week has each entry point

- **WHEN** the seeded decisions older than one day are counted by `entry_point`
- **THEN** `gateway`, `hook` and `connect` each have at least one

#### Scenario: no content in the log

- **WHEN** every seeded decision's `refs` and `findings` keys are listed
- **THEN** none is `prompt`, `body`, `text`, `content` or `answer`

### Requirement: The seeded week has the live demo's shape

The Northwind seed's week SHALL hold the Applicant helper's gateway calls on behalf of Maya, as the demo's live beats make them, and its rows SHALL fall in Ottawa business hours, varying from day to day, the same on every reset. Copilot's reads SHALL each act for a different person, and the week SHALL hold one personal-information call that `pii-stays-in-canada` blocks, decided as the seeded rules decide it.

#### Scenario: the Applicant helper searches for Maya (unit test)

- **WHEN** the seed runs with `auro.seed_now` set to 2026-12-01T00:30:00Z, and its decisions older than one day are listed
- **THEN** at least three are `gateway` decisions by `applicant-helper` on behalf of `maya.chen`, a `call` on `case-system.search-cases`, `allow`, winning `applicant-helper-uses-case-tools`

#### Scenario: Maya's update is held and approved (unit test)

- **WHEN** the same seed's decisions by `applicant-helper` on `case-system.update-case` are listed in `seq` order
- **THEN** the first is `pending`, winning `case-updates-need-approval`. Its approval is `approved`, `decided_by` `jordan.blake`, with `on_behalf_of` `maya.chen` and a `context.reason`, and has a `teams` notification with `sent_at` set. A later decision is `allow` with the same `approval_id`, and the approval's `decided_at` falls between the pending decision's `at` and the retry's

#### Scenario: a working week in Ottawa (unit test)

- **WHEN** the seed runs with `auro.seed_now` set to 2026-12-01T00:30:00Z, then to 2027-06-03T09:00:00Z, and its decisions older than one day are read in `America/Toronto`
- **THEN** each falls between 09:00 and 17:00, none falls on a Sunday, each Saturday has fewer rows than any weekday, at least three dates have different counts, and no two dates share every time of day

#### Scenario: a reset on a Sunday morning (unit test)

- **WHEN** the seed runs with `auro.seed_now` set to 2026-11-29T13:00:00Z, 08:00 on a Sunday in Ottawa
- **THEN** the oldest seeded decision is at or before 2026-11-23T13:00:00Z, and the ready pack's period covers its day

#### Scenario: the same figures on any weekday (unit test)

- **WHEN** the seed runs with `auro.seed_now` on a Sunday (2026-11-29T13:00:00Z), a Monday (2026-11-30T15:00:00Z) and a Friday (2026-11-27T15:00:00Z), and design.md's two counting queries run after each
- **THEN** each gives the same result all three times, the figures in design.md: Auro gateway 24 allowed, 2 blocked, 7 sent for approval; Live hook 5 and 2; Activity check 3 and 4, counted by read; approvals 5 approved, 1 denied, 1 pending

#### Scenario: the same week on every reset (unit test)

- **WHEN** the seed runs twice on empty databases with the same `auro.seed_now`
- **THEN** both hold the same decision ids with the same `at` values

#### Scenario: Copilot reads for six people (unit test)

- **WHEN** the seed runs with `auro.seed_now` set to 2026-12-01T00:30:00Z, and its `connect` decisions older than one day that no decision supersedes are listed
- **THEN** there are six, one on behalf of each of `maya.chen`, `jordan.blake`, `priya.nair`, `sam.okafor`, `lena.ortiz` and `arjun.mehta`, on at least three different resources. Three are `deny` with `pii` in their data classes, and three are `allow` with only `internal`

#### Scenario: a residency deny (unit test)

- **WHEN** the same seed's `gateway` decisions whose result is `deny` are listed
- **THEN** exactly one is by `intake-agent`, with no `on_behalf_of`, an `invoke` of `model-e` with the data class `pii`, winning `pii-stays-in-canada`, and its reason is "Blocked by pii-stays-in-canada in approved-models: Personal information goes only to models hosted in Canada."
- **AND** the seeded rules decide that call `deny`, with reason code `forbidden`, winning `pii-stays-in-canada`, with the same reason

### Requirement: The demo pack matches the seed

The seeded evidence pack's file SHALL show the figures of the seed it ships with, under the console's labels, and SHALL NOT be marked as a sample.

#### Scenario: the figures (walkthrough)

- **WHEN** the local stack is reset with `make db-reset`, and the pack is downloaded from `/evidence`
- **THEN** its count of allowed, blocked and sent-for-approval decisions for Auro gateway, Live hook and Activity check, and its approvals line, equal what design.md's two counting queries give

#### Scenario: not a sample (walkthrough)

- **WHEN** the pack's text is extracted
- **THEN** it holds no "SAMPLE" or "not generated", and no section that says it has nothing to show, and under the Live hook and Activity check figures it says "Illustrative: Live hook and Activity check aren't live in this deployment."

### Requirement: Model Y is in Canada East

The seed SHALL put Model Y's model in Canada East, where ADR-010 and ADR-020 put the demo's models.

#### Scenario: Model Y's region

- **WHEN** the seed has run
- **THEN** `registry.model` for `model-y` has `region = 'canadaeast'`

### Requirement: Northwind's data for the agents

The seed SHALL declare Northwind's applications as `applicant-files`, and its case decisions, HR payroll and staff policies library, as registry resources with a residency and a coverage, and no agent SHALL be permitted to read HR payroll.

#### Scenario: the resources exist

- **WHEN** the seed has run
- **THEN** `registry.resource` holds active, seeded rows for `applicant-files`, case decisions, HR payroll and `policy-library`, each with `residency = 'CA'`, and exactly one `data_source` with purpose `application_assessment`

#### Scenario: HR payroll is out of the agents' reach

- **WHEN** `auro test-policy` runs `demo/northwind/cases.yaml`
- **THEN** it holds at least one case each for `agent:intake-agent`, `vendor_agent:applicant-helper` and `vendor_agent:m365-copilot` reading HR payroll, and one for a vendor agent reading it on behalf of `person:jordan.blake`, every case where an agent reads HR payroll expects `deny`, with reason code `forbidden` or `no_permit`, and all of them pass

### Requirement: The seeded policies name the apply that wrote them

The seed SHALL set `last_apply_id` of Northwind's three policies, `privacy-act-starter`, `approved-models` and `northwind-access`, to the apply it seeds, so the console's Policies screen can show the commit.

#### Scenario: the three policies (unit test)

- **WHEN** the seed has run
- **THEN** each of the three policies' `last_apply_id` is the seeded apply, whose repo is `northwind/policy` and whose status is `applied`, and `registry.Reader.Policy` for each, in `internal/registry`'s tests, has a `LastApply` with that commit

### Requirement: Model C is Claude, for internal and public data only

The Northwind seed SHALL register `model-c`, "Model C", an active `model` resource in the US with provider `anthropic` and the model id `claude-sonnet-5-5`, approved for `internal` and `public` data only. No rule SHALL name it.

"(walkthrough)" scenarios run on UAT. The rest are locked.

#### Scenario: the seed's row

- **WHEN** the seed has run on an empty migrated database
- **THEN** `registry.resource` holds one row keyed `model-c`, of type `model`, display name `Model C`, source `seeded`, status `active`, residency `US`. Its `registry.model` row has provider `anthropic` and version `claude-sonnet-5-5`, and its one `registry.model_approval` row with `effective_to` null is `approved`, with `allowed_data_classes` exactly `internal` and `public`

#### Scenario: no rule names it

- **WHEN** the seed has run, and every rule's Cedar text is read
- **THEN** none holds `model-c`, and only `pii-to-approved-model` holds a `@route_to`, which is `model-y`

#### Scenario: the approved list names it

- **WHEN** `internal/models`' `Parse` reads `demo/northwind/resources/models.yaml`
- **THEN** it returns three models with no error, and the one whose `provider` is `anthropic` has `version` `claude-sonnet-5-5`, `residency` `US`, status `approved` and `allowed_data_classes` exactly `public` and `internal`

#### Scenario: the intake agent calls Model C

- **WHEN** the seeded rules decide a `gateway` call by the intake agent, with no person acted for, to invoke `model-c` with no data classes
- **THEN** the decision is `allow`, with no route

#### Scenario: personal information goes to Model Y

- **WHEN** the seeded rules decide the same call with the data class `pii`
- **THEN** the decision is `allow`, routed to `model-y`, by `pii-to-approved-model`

#### Scenario: a call to Claude on UAT (walkthrough)

- **WHEN** UAT runs a frozen branch with this change after a reset, `auro-uat` holds the real Anthropic key, and the intake agent app's token is sent with a say-hello request for `model-c` from a container on `auro-uat`'s network
- **THEN** it returns HTTP 200 with a non-empty `choices[0].message.content`, and the response's `model` is `claude-sonnet-5-5`
- **AND** its `decisions.decision` row has entry point `gateway`, `result` `allow`, `actor_id` the principal keyed `intake-agent` and `resource_id` the resource keyed `model-c`, and `/decisions` in the console shows it with Model C

#### Scenario: personal information on UAT (walkthrough)

- **WHEN** the same request is sent with `x-auro-data-classes: pii`
- **THEN** it returns HTTP 200, the response's `model` is `gpt-4o-2024-11-20`, and its decision row's `routed_to_id` is the resource keyed `model-y`

#### Scenario: UAT's key stays out of the repo

- **WHEN** `deploy/compose/coolify.uat.env.example` is read, and `trivy fs --scanners secret --secret-config trivy-secret.yaml .` runs
- **THEN** `ANTHROPIC_API_KEY` there is still a placeholder, and the scan finds nothing in `deploy/compose/`

### Requirement: Northwind has six staff

The Northwind seed SHALL hold six people, `maya.chen`, `jordan.blake`, `priya.nair`, `sam.okafor`, `lena.ortiz` and `arjun.mehta`, each with an `oidc` identity whose subject is the fixed id of the user with the same username in both `config/keycloak/auro-realm.json` and `config/keycloak/auro-realm.dae.json`. Sam Okafor, Lena Ortiz and Arjun Mehta SHALL have no realm role and be in no group, so none of them approves, and the console shows them only its no-role screen.

#### Scenario: the seed and the realms name the same people (unit test)

- **WHEN** the seed has run on an empty migrated database, and the users of both realm files are read
- **THEN** `registry.principal` holds exactly those six active `person` rows, each has one `oidc` identity under the seed's issuer, and its subject is the `id` of the realm user whose `username` is its key, in both files, and each file holds exactly those six users

#### Scenario: the new staff approve nothing (unit test)

- **WHEN** the seed has run, and both realm files are read
- **THEN** no `registry.group_member` row names `sam.okafor`, `lena.ortiz` or `arjun.mehta`, and their realm users have no `realmRoles` in either file
