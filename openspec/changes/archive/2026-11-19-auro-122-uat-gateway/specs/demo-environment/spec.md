## MODIFIED Requirements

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
