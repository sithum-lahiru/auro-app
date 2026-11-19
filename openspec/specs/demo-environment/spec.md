# demo-environment Specification

## Purpose

What UAT guarantees for the 1 December demo (AURO-62, ADR-003, ADR-010, ADR-012, ADR-013, ADR-020): one Azure VM in Canada Central on Coolify, where people sign in through the demo tenant's Entra with no secret and as their seeded principal, models are keyless Standard deployments in Canada East, and a reset gives the demo its starting state.

The "(walkthrough)" scenarios need the Auro UAT subscription, so people run them on UAT from `demo/northwind/WALKTHROUGH.md`, AURO-123 first, once it stands UAT up. The others are locked. The checks that can only run in the demo's last week, the public addresses and the acceptance run, are in the walkthrough too.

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

UAT's models SHALL be `gpt-4.1-mini` 2025-04-14 and `gpt-4o` 2024-11-20 as Standard deployments on an Azure OpenAI account in Canada East with local auth off, reachable only with the gateway identity's Entra token.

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
