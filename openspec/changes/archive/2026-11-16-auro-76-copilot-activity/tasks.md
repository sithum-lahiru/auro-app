# Tasks: AURO-76 Connect reads Microsoft 365 Copilot activity

Foundations first. Each group stays under 600 changed lines, excluding generated files, so it can be one sub PR into `AURO-76/piyal/CopilotActivity`. A group that still runs over splits into two sub PRs in the same order, logged as a Low deviation.

**Gates before group 1:**
- AURO-89 is on `develop`, with `authorizer.proto`, `internal/policy` and `policytest`.
- The locked tests from `specs/` are written with `/tests-from-plan` by this plan's reviewer, not by Piyal, and nobody edits them afterwards. They can't pass until group 6.

Groups 7 to 9 are Python only and don't depend on groups 2 to 6. Once group 1 has generated `python/models`, they can be built alongside them. The walkthrough, once in group 10, is AURO-124's.

## 1. The contract (`-Contract`)

- [x] `api/typespec/connect.tsp` as `design.md` gives it, imported by `main.tsp`, with the bearer scheme on `ConnectRuns`, `@minItems(1)` on the label batch and `@minLength(1)` on both label ids
- [x] `make generate`. Check the OpenAPI document passes ADR-030's enforcement test, and record the batch-write shape in `deviations.md` if the test needs a change
- [x] `python/models` regenerates with the Connect models

## 2. The service token (`-ServiceToken`)

- [x] Registry config: `AURO_CONNECT_TOKEN_SHA256`, optional, 64 hex characters, never printed
- [x] Start-up: with the hash set, create the `connect` app principal if it's missing. Refuse to start if one exists but isn't an active `app`
- [x] `internal/api`: Connect's operations take only a matching bearer token, and every other operation refuses one. Constant-time compare, and the token is kept out of every log
- [x] Table tests for each row of the token rules and the start-up cases, plus a log-capture test

## 3. Runs and labels (`-Runs`)

- [x] `internal/connect`: sqlc queries for `source`, `sync_run` and `registry.label`, as `auro_registry`
- [x] `create` as `design.md` orders it, in one transaction: upsert and lock the source row, close a run left `running` for over 1 hour as `abandoned`, answer `run-in-progress` if one is still running, then insert. A test opens ten runs at once and gets one 201
- [x] `succeed` and `fail` lock the run row before checking it's `running`
- [x] `succeed` moves the cursor and `cursor_updated_at` in the same transaction as closing the run. `fail` stores the code only
- [x] `putLabels` upserts by vendor, account and external id, resolves `parentExternalId`, and retires what's missing
- [x] Handlers in `internal/api`, with `wrong-kind`, `run-not-running` and `not-found`

## 3b. Retiring Connect (`-Revoke`)

Added by plan amendment after group 3 merged, so it's its own sub PR into `AURO-76/piyal/CopilotActivity`. It waits for its locked test, which the plan's reviewer adds with `/tests-from-plan` once this amendment merges.

- [x] `internal/registry`: `ConnectActive(ctx, tx, id)`, which joins the caller's transaction and returns `ErrConnectUnusable` unless the principal is an active `app`
- [x] `internal/connect`: each operation's first transaction calls it first, `putInteractions` included, in the transaction `CheckInteractionsRun` already opens, and `internal/api` answers 401 `no-session` for it, writing nothing
- [x] `cmd/registry/README.md`: to cut Connect off, retire the principal, then unset `AURO_CONNECT_TOKEN_SHA256` before the next restart
- [x] Tests: a principal retired mid-run is refused on open, succeed, fail, labels and interactions, and nothing is written, a source row included

## 4. The Authorizer client and the record step (`-Decide`)

- [x] `internal/authorizerclient`, beside `internal/policy`: dials `AURO_AUTHORIZER_ADDR` on `authorizerpb` with a 2 s deadline, and maps gRPC codes to unavailable or internal. Unset means interactions answer 503
- [x] `internal/connect` declares the one-method interface it needs, and its tests use `policytest.Fake`
- [x] `api/typespec/connect.tsp`: `labelAtCheck`'s doc comment says an audit item carries it for a file the audit lists only in `Contexts`, then `make generate`. The shape doesn't change, so only descriptions change in the generated files
- [x] Build every `DecideRequest` in the batch from the field table, with each label once, an audit item's `label_at_check` counted as well as its `label_at_read`, and the resource from the first item that has one, and run AURO-89's `Validate` on all of them before writing. A failure is 400 naming the index and field
- [x] The first transaction, committed before any `Decide`: resolve or insert observed principals and identities under a savepoint with `ON CONFLICT (issuer, subject) DO NOTHING` and a read back, then write the interaction row
- [x] The simplest path end to end: a new export row, then a second transaction that calls `Decide` and stores the provisional decision id. Group 5 adds the lock, applying the tables again, and every other row
- [x] On a failed call, stop the batch: 503 for `UNAVAILABLE`, `DEADLINE_EXCEEDED` and `RESOURCE_EXHAUSTED`, and 500 with the code logged for anything else, tested through the endpoint
- [x] Go tests against a fake gRPC server built on `policytest`, which checks on its own connection that the interaction is committed, and the person too when the request names one. One test sends an audit item with both label fields, and checks both reach the request

## 5. Matching (`-Matching`)

- [x] The second transaction in full: lock the rows with `SELECT … FOR NO KEY UPDATE` in id order, apply the tables again, call `Decide` only if still needed, then store the decision id and the row changes
- [x] The rest of the export table, where an export decides only a `provisional` row with neither decision
- [x] Items merge by ref: a new ref is added, and a ref already there gains the incoming `label_at_read` and has its `label_at_check` replaced by the incoming one, when it has one
- [x] The four ordered audit rules, with rule 3 taking the closest candidate and falling to rule 4 on a tie or with no person. Reruns of every row
- [x] Table tests for every row, an export after its audit, two candidates and a tie, and the item merge: a new ref added, a stored `label_at_check` replaced, and an audit with only `labelAtRead` confirming an export's row keeping the export's `label_at_check`

## 6. The seed and its settings (`-Seed`)

- [x] Seed: `m365-copilot`'s identity; an Entra identity for each person in `auro.seed_microsoft_people`; a label mapping for each pair in `auro.seed_microsoft_labels`; each skipped when its settings are unset, and failing on an unknown person key or data class. The `northwind-m365` system with the `policy-library`, `northwind-sharepoint` and `northwind-onedrive` data sources. Every new identity and resource row has source `seeded`, as AURO-67's locked seed test wants. `registry.label_mapping` has no `source` column
- [x] `scripts/db-reset.sh` reads the optional `AURO_SEED_MICROSOFT_*` values from `.env` and sets them for the seed's session with `\getenv`, never printing them. `deploy/.env.example` lists them, commented out
- [x] `docs/DEPLOYMENT.md` step 10 gains the three session `SET`s, and `cmd/registry/README.md` says how a laptop sets them. ADR-012's consequence about the seed and Entra ids is updated

## 7. Connect's config and credential (`-Config`)

- [x] `uv add` the ADR-005 libraries: `msgraph-sdk`, `microsoft-agents-m365copilot`, `httpx` and `azure-identity`, pinned
- [x] `config.py`: strict config file, `${NAME}` from the environment, with `ref_key` required. `config/connect/connect.example.yaml` with Northwind values, ending with the SharePoint and OneDrive catch-alls
- [x] `credential.py`: certificate, or workload identity
- [x] Unit tests for the config's refusals

## 8. Connect's Microsoft sources (`-Microsoft`)

- [x] `labels.py`, and `export.py` with `label_at_check`, `sharepointIds` by `$select`, both `createdDateTime` bounds, and a first run that reads 7 days back
- [x] `mapping.py`: keyed refs on SharePoint's item id, or the normalised URL without one, only files with a URL as items, plus labelled audit entries without one, with no `resourceKey`, sites to resource keys on whole path segments, after dropping a sharing link's `/:x:/r` segments, bodies dropped at parse, the `appClass` table, items de-duplicated with a labelled item winning a shared ref, different labels in the same field kept apart, and a `labelAtRead` and a `labelAtCheck` on one ref sharing an item, on the plain ref when a conflict has keyed another, with the longer matched site, `Doc.aspx` links by `sourcedoc`, capped at 32 with labelled items first, then sent longest matched site first, an empty label id as no label, and no interaction sent without a mapped item. Try `$select` without `body`, and record the result in `deviations.md`
- [x] Request URLs kept out of the log: the `httpx` logger at WARNING, and a Graph error logged by its status and error code, never its message
- [x] Unit tests on fictional fixtures for each of those, including the log-capture test from `specs/`, which also searches for each URL's Graph share id

## 9. The audit and the loop (`-Audit`)

- [x] Before building: on the demo tenant, as Maya, ask Copilot in Word once with the applicant file open, and check in Purview's audit search whether the record lists it in `AccessedResources` or only in `Contexts`. Only in `Contexts` means stop and amend the plan. It was only in `Contexts`, and this plan is amended
- [x] Before building: put Connect's certificate on its app now, ahead of group 10, which then only documents it in `deploy/entra/README.md`. Then make one `/shares` call under it for each URL form the Word record showed, the `Doc.aspx` link and the plain path. A 404 for a file that exists means stop and amend the plan. Ran 12 Nov: a site file's `Doc.aspx` link answered 403, not 404, and the routes without `/shares` failed too, so a further amendment settles the route before this group is built
- [x] `audit.py`: start `Audit.General` if needed, windows on `contentCreated` of at most 24 h and at most 7 days back, `NextPageUri`, `CopilotInteraction` only, one interaction per prompt message, `AccessedResources` entries with a `SiteUrl` on a configured host as items, and labelled entries on another host or without a URL with no `resourceKey`, every key read without regard to case, `AppHost` through the `appClass` table
- [x] `Contexts`: resolve each URL on a configured host through the export's drive-item lookup and `extractSensitivityLabels`, keyed on `listItemUniqueId`, with the label as `labelAtCheck` and the `resourceKey` from the drive item's `webUrl`. Hold back the interaction on a 404 or 403 and count it `unresolved`, and fail the run with a `microsoft_` code on throttling
- [x] `api.py`: the Auro API client on `python/models`, with the bearer token. `AURO_API_URL` must be `https://` except on loopback
- [x] `loop.py`: one task per source, on its schedule. Open the run, read, send in batches of 100, then succeed or fail with a code: `authorizer_unavailable` on a 503, `rejected_batch` on a 400 or 500, logging the index and field. Skip a tick on `run-in-progress`, and honour `Retry-After`
- [x] One `connect.run` log line per run, with items dropped, ref conflicts and interactions `unmapped` or `unresolved`
- [x] Unit tests for the windows, the cursor, the batch size and a failed run, plus the `Contexts` and link scenarios from `specs/`

## 9b. A site file's `Doc.aspx` link (`-Route`)

Added by plan amendment after group 9 was built, so it's its own sub PR. It waited for the demo-tenant check, done on 14 Nov. Thahsan said the same day that its five unit-test scenarios are enough, so it has no locked tests.

- [x] Before building: on the demo tenant, run design.md's four steps for the applicant file's `Doc.aspx` link and for a OneDrive `Doc.aspx` link, first as Connect is today, with the id with and without braces, then with the libraries listed by the site's path (`/sites/{hostname}:/{site path}:/drives`), and record each step's status. Only if the site is refused both ways, consent `Sites.Read.All` and run them again. A 404 from the item lookup for a file that exists, either way, means stop: the route is dropped, and Word prompts on site files stay held back. Done on 14 Nov: both links resolve as Connect is today, with the id without braces (design.md, "The check's result")
- [x] `export.py`'s `resolve_file`: a `Doc.aspx` link with a `sourcedoc` takes the site by its path, its libraries, and Get driveItem by `sourcedoc` in each until one answers, checked against `listItemUniqueId`. Anything short of a checked drive item sends the link to `/shares` as today. A run keeps each site's id and libraries, or that its lookup was refused. Every other URL still goes through `/shares`
- [x] If the check needed it: `Sites.Read.All` in `deploy/entra/README.md`'s table for Connect, used for a site's id by its path, with the demo tenant's consent. Not needed: the check passed without it
- [x] Unit tests: the five `Doc.aspx` scenarios from `specs/`, a site's id and libraries read once a run, a refused site asked once a run, and the log-capture test over the new requests, searching for the site's path too

## 9c. Copilot Chat's files from the audit alone (`-ChatFiles`)

Added by plan amendment on 14 Nov, on Thahsan's decision of 13 Nov. It's small, so it can ride with the follow-up to #244 and #245.

- [x] Before building: on the demo tenant, a Copilot Chat prompt naming the site's applicant file, then the export and the audit read for it. Done on 13 and 14 Nov: the export lists no file, and the audit lists it with its label
- [x] `mapping.py`: the audit's `Office` becomes `chat`, and `SharePoint`, from either source, becomes `sharepoint`
- [x] Unit tests: the two scenarios from `specs/`, "a Chat prompt's export record" and "the audit's app hosts"
- [x] `docs/data-model.md`, scene 1: a Chat prompt's row comes from the audit alone, in the text and the open points. The swimlane's SVG only if it shows otherwise

## 10. Wiring, docs and the demo tenant (`-Wiring`)

- [x] `deploy/compose/coolify.yaml` and `coolify.env.example`: Connect's env, with `AURO_API_URL` as `${AURO_PUBLIC_URL}`, its config file and certificate mounted read-only, plus the registry's two new values. `deploy/compose/compose.yaml` doesn't change. Done for the values, with the certificate from a secret variable in place of a mount, and ticked on 15 Nov as Thahsan asked. The config file's mount is the open Medium entry in `deviations.md`, and isn't part of this task any more
- [x] `deploy/.env.example`: the laptop values, commented out
- [x] `python/connect/README.md`: run it on a laptop against the demo tenant and the registry on `127.0.0.1:8080`, and the stopped-source query and log filter, which also lists `connect.run` lines with `unresolved` above zero. `cmd/registry/README.md`: the two new values
- [x] `deploy/entra/README.md`: Connect's certificate, added by hand on the demo tenant

### Moved to AURO-124 by plan amendment, 15 Nov

These two need the demo tenant (AURO-78), so they're AURO-124's and no longer this change's. They're kept here as written, unticked, but for one step: applying Northwind's Cedar pack is taken out, since the seed loads the rules since AURO-19 and `make db-reset` is enough (`deviations.md`). A rehearsal on the test tenant ran on 15 Nov (`deviations.md`).

- [ ] At least 12 hours before the walkthrough, on the demo tenant: the certificate is on Connect's app; a `NorthwindPolicyLibrary` site holds an unlabelled fictional file; Maya's OneDrive holds a fictional copy of the applicant file, labelled Personal Information; and `Audit.General` is started with one `subscriptions/start` call under Connect's certificate, which `python/connect/README.md` gives, or by running the stack once early
- [ ] Walkthrough on the demo tenant once D-001 and D-002 are on `develop`, after `make db-reset` with the three seed values, with interactions made fresh on the day:
  1. in Copilot Chat, naming the file, a question about the labelled applicant file leaves no row until the audit has it, then arrives `unmatched`, flagged with the reason naming `no-pii-reads-by-vendor-agents`;
  2. a question about the labelled copy in Maya's OneDrive arrives the same way, with resource `northwind-onedrive`, flagged by the same rule;
  3. a question about an unlabelled file in the policy library arrives the same way, as an allowed row;
  4. at least 5 minutes later, in Word, with the OneDrive copy of the applicant file open, a question about it arrives as a provisional row, flagged by the same rule, from the export's `contexts`. The site copy waits for group 9b's route, and is tried the same way if 9b has landed by then;
  5. the audit records the three Chat rows as their only decisions, and confirms the Word row with a superseding one, carrying the OneDrive copy's label. Word's records took about 100 minutes on 14 Nov and Chat's up to 12 hours, so wait on that, and note when each arrives;
  6. record whether the join was by ids, whether each file's export and audit items merged, and whether the export listed Word's open document, in `deviations.md` and in `docs/data-model.md`'s open points

## 11. Connect's token in the role table (`-RoleTable`)

Added by plan amendment on 16 Nov. AURO-64 reaches `develop` first, so this is this change's, as #149 agreed and #290 hands over. It's one sub PR, and the final PR waits for it.

- [x] Wait for AURO-64 on `develop`, then merge `develop` into the feature branch. `TestEveryOperationHasARole` and the locked run tests fail until the next two tasks are done
- [x] `roles.go`: `connectToken` on `access`, `allows` passing it only with Connect's marker and refusing the marker on every other entry, `anySession` ones included, and the five `ConnectRuns` operations as `connectToken` entries, each with the title "Only Auro Connect can use this operation."
- [x] `bearer.go`: `requireConnect` sets the marker with `withConnect(ctx)` in its `default:` branch, under an unexported key
- [x] Unit tests: `TestEveryOperationHasARole` accepts `connectToken` and fails an entry with more than one kind; `TestRequireRole` covers a token entry with and without the marker, and the three "never" scenarios from `specs/`, `GetMe` with the marker among them; an `internal/api` test through `NewHandler` for Connect's token with a session's cookie on a console operation, which the locked tests cover only on `/api/v1/me` with no cookie
- [x] This change's locked tests pass unchanged, and `scripts/check-locked-tests.sh auro-76-copilot-activity` shows no change
- [x] `/self-review` again, with the role table in. It ran on 15 Nov, before this group existed
- [x] The final PR into `develop` archives the change again, as its last commit. Carry back the Purpose that `e550e15` gave `openspec/specs/connect-ingest/spec.md`, with its sentence on "(unit test)" scenarios widened: they're the implementer's, in Connect's own tests or, for the role table, the registry's Go tests in `internal/api`

