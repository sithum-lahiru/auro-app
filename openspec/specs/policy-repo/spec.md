# policy-repo Specification

## Purpose
What a policy repo holds and how it loads (AURO-74, ADR-029, ADR-037): one rule per `rules/<key>.cedar` file whose `@id` is its name, one policy per `policies/<key>.yaml` naming its rules in order with a version and an optional scope, checked against `PolicyFile.json`; Auro's defaults as one repo at `packs/`, and a client repo that pins the defaults it applies in `defaults.yaml`; `repo.Load` refusing a bad repo as a whole, never loading part of it; and each rule's registry fields, its action, effect, description and hash, read from its Cedar for apply.

## Requirements

### Requirement: A policy repo holds rules and policies apart

A policy repo SHALL hold `rules/<key>.cedar`, each one Cedar policy, and `policies/<key>.yaml`, each a policy's `key`, `name`, `version`, optional `base_version` and `maps_to`, optional `scope`, and its ordered `rules`. Auro's defaults SHALL be the repo at `packs/`, origin `auro_default`. A client repo's policies SHALL be origin `custom`, and MAY reference an Auro rule by key.

#### Scenario: today's packs load as the seed holds them (unit test)

- **WHEN** `repo.Load` reads `packs/` and `demo/northwind/policy/`
- **THEN** its rules and policies equal `seed.sql`'s 19 rules, three policies, their positions and the starter's scope, row for row

### Requirement: The repo loader refuses a bad repo whole

The loader SHALL refuse the whole set, naming the file, on: a policy file that fails `PolicyFile.json` (an unknown field or scope kind, a bad `principal_type`, a rule named twice, a version that isn't semver); a file name that isn't its `key`; a rule file that isn't exactly one policy, or whose `@id` isn't its name; a key in two repos; a policy naming a rule no repo holds. A rule no policy holds SHALL be a warning.

#### Scenario: each refusal names its file (unit test)

- **GIVEN** the two repos, changed in turn so that: a rule file holds two policies; a rule file's `@id` differs from its name; `northwind-access.yaml` names `no-such-rule`; it names `case-files-stay-in-the-agency` twice; a client rule takes the key `model-approval`; the starter's scope says `principal_type: robot`; a policy has a field `owner`; its version is `one`; `defaults.yaml` pins `no-such-default`, or `privacy-act-starter: 0.1.0`, a version `packs/` no longer ships
- **WHEN** `repo.Load` reads them
- **THEN** each is an error wrapping `policy.ErrRefused` that names the file

#### Scenario: a rule in no policy (unit test)

- **GIVEN** the two repos, plus `rules/unused.cedar` that no policy names
- **WHEN** `repo.Load` reads them
- **THEN** it succeeds with a warning naming `unused`

### Requirement: A client repo pins the Auro defaults it applies

A client repo's `defaults.yaml` SHALL name each Auro default it applies and its version. A pinned default SHALL be `active` and every other default `not_applied`. The loader SHALL refuse a pin naming no Auro default, or a version `packs/` doesn't ship, and SHALL warn when a client repo has no `defaults.yaml`, applying none. Auro's repo loaded alone SHALL treat every default as `active`.

#### Scenario: Northwind pins both defaults (unit test)

- **WHEN** `repo.Load` reads `packs/` and `demo/northwind/policy/`, whose `defaults.yaml` pins `privacy-act-starter` and `approved-models` at `0.2.0`
- **THEN** all three policies are `active`, as in `seed.sql`

#### Scenario: an unpinned default (unit test)

- **GIVEN** Northwind's `defaults.yaml` pins only `privacy-act-starter`
- **WHEN** `repo.Load` reads the two repos
- **THEN** `approved-models` is `not_applied`, and `Rules` holds none of its rules

### Requirement: The loader gives apply each rule's registry fields

Each loaded rule SHALL carry `registry.rule`'s `action`, `effect`, `description` and `content_hash`, read from its Cedar: the action from `action == Action::"x"`, else none; `permit` as allow, `forbid` as deny, `require_approval` or `route` by `@outcome`; the description from `@rule`; the hash as the hex sha256 of its text from the first annotation, less comment lines. It SHALL read only `rules/*.cedar`, `policies/*.yaml` and `defaults.yaml`.

#### Scenario: the fields match the seed (unit test)

- **WHEN** `repo.Load` reads `packs/` and `demo/northwind/policy/`
- **THEN** each of the 19 rules' action, effect, description and content hash equals its row in `seed.sql`

#### Scenario: other files are ignored (unit test)

- **GIVEN** Northwind's repo also holds `cases.yaml`, `resources/models.yaml` and `rules/README.md`
- **WHEN** `repo.Load` reads it
- **THEN** it loads as without them, with no warning

### Requirement: Auro's defaults name no client

No rule in `packs/` SHALL name a client's system, tool, model or group: no `system::`, `tool::` or `model::` entity literal, no `@approvers` and no `@route_to`. A gate, route or grant on a client's own things SHALL live in that client's repo. `privacy-act-starter` and `approved-models` SHALL ship at `0.2.0`, without the three rules that named Northwind's, and `approved-models` SHALL hold `pii-stays-in-canada`.

#### Scenario: the defaults are client-neutral (unit test)

- **WHEN** `repo.Load` reads `packs/` alone
- **THEN** no rule's Cedar holds `system::`, `tool::`, `model::`, `@approvers` or `@route_to`; `privacy-act-starter` holds `vendor-agents-act-for-a-person`, `no-pii-export-by-vendor-agents`, `no-pii-reads-by-vendor-agents` and `reads-only-for-a-held-purpose`, and `approved-models` holds `model-approval` and `pii-stays-in-canada`, each at `0.2.0`

#### Scenario: Northwind holds its own gates and route (unit test)

- **WHEN** `repo.Load` reads `packs/` and `demo/northwind/policy/`
- **THEN** `case-writes-need-approval`, `case-updates-need-approval` and `pii-to-approved-model` have origin `custom` and are held by `northwind-access` alone, at positions 11, 12 and 13; `pii-stays-in-canada` has origin `auro_default` and is held by `approved-models` alone, at position 2; each has the same content hash as before the move
