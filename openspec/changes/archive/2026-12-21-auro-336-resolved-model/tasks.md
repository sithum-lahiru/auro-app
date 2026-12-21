# Tasks: AURO-336 GW-2, record the resolved model id on every gateway response

Stacked sub PRs into `AURO-336/kasun/ResolvedModel` (design.md, decision 8), then one final PR into `develop`. Kasun builds it, and Piyal reviews the plan and writes the locked tests. Group 5 runs after the merge.

## 0. Before code

- [x] 0.1 The laptop check, during the plan review, thrown away afterwards (design.md, decision 2):
  - Run the pinned v1.7.0 gateway image with a throwaway copy of `config.local.yaml`. Its `logging.otlp` block is design.md's, but it sends to a throwaway OTLP receiver: `make up OBSERVE=1`'s collector, with a throwaway config that prints logs. `auro.decision_id` is replaced by `auro.route: extauthz.route`, because the Authorizer doesn't send a decision id yet.
  - Send a plain call and a streamed call to `model-x` on Ollama, then a call the Authorizer denies: an unknown model, `model-z`, because the local realm has no second client the gateway accepts.
  - Repeat the plain and streamed calls on Anthropic, with a target on `anthropic` and `claude-sonnet-5-5`, as AURO-210's task 0.3 did. Read the key from Vaultwarden into the shell without echo.
  - Stop the receiver and send the plain call again.

  Write into design.md, decision 2:
  - where the added fields land in the record;
  - what `llm.requestModel` and `llm.responseModel` hold on each call. `config.local.yaml` sends every target to the Ollama model, so on a laptop `llm.requestModel` should name that model, not `model-x`;
  - whether the stdout access log still prints;
  - whether the denied call sent a record;
  - whether the call with the receiver stopped returned 200 in its usual time;
  - whether the exporter retried;
  - how long each report took to reach the receiver after its response ended, so the end-to-end scenarios' 10 seconds is well above it.

  Correct the config diff and the attribute table to what ran. Stop and amend on anything in design.md's "Stop and amend". Check: design.md records the answers, and its config block is the one that ran, before the plan PR merges
- [x] 0.2 Tell Sabesan where the id lives, for AURO-332's task 0.4: `decisionlog.Reader.LatestResolved`, over `decisions.model_response`, keyed by registry model key, with null resolved ids left out. Claude drafts the message, and Kasun sends it. Check: Sabesan has confirmed, and the plan PR links his reply or his plan's change
- [x] 0.3 `/tests-from-plan`, run by Piyal once the plan merges into the feature branch. Done when `scripts/check-locked-tests.sh auro-336-resolved-model` passes on the feature branch

## 1. The table and its reads (sub PR 1)

- [x] 1.1 The migration, as design.md's Interfaces show, with a timestamp later than everything on `develop`. Check: `make db-reset` runs it, `internal/db`'s upgrade test passes, and the locked "a rewrite" and "the registry's role" pass
- [x] 1.2 `InsertModelResponse` and `LatestResolvedModels` in `internal/decisionlog/queries.sql`, then `make generate`. Check: `make generate` a second time gives no diff
- [x] 1.3 `ModelResponse`, `Writer.AppendModelResponses`, `LatestModel` and `Reader.LatestResolved`, with store tests as `auro_authorizer` and `auro_registry`. They cover an allowed decision, a denied one, one on the hook, one older than a day, a second report, a moved call's model, a null resolved id, reports arriving out of their decisions' order, and two decisions at the same time. Check: the store tests and the locked "the newest per key" pass
- [x] 1.4 `docs/data-model.md`:
  - the table under `decisions`;
  - the "Usage" note, pointing to it;
  - "Who writes what", which needs no new grant;
  - the hour's check query that design.md's "Observability" names.

  Check: the doc names the table's columns as the migration has them

## 2. OTLP's contract (sub PR 2)

- [x] 2.1 Copy `collector/logs/v1/logs_service.proto`, `logs/v1/logs.proto`, `common/v1/common.proto` and `resource/v1/resource.proto` from one `opentelemetry-proto` release tag into `third_party/opentelemetry-proto/`, byte for byte, keeping their paths. Add a README with the source, the tag, the last commit and each file's sha256, as `third_party/agentgateway/README.md` has. Check: each sha256 matches the README, and the files are unchanged from the tag
- [x] 2.2 `third_party/opentelemetry-proto/buf.yaml` and `buf.gen.yaml`, overriding each `go_package` into `internal/generated/otlp/`, and the `make generate` step that runs them. Check: `make generate` twice gives no diff, and the generated packages build
- [x] 2.3 A depguard rule in `.golangci.yml`: only `internal/gatewaylog` imports `internal/generated/otlp/...`. Check: `make check` passes, and the rule names the package

## 3. The Authorizer takes the gateway's reports (sub PR 3)

- [x] 3.1 `internal/extauthz`: the allow's metadata carries `decision_id` beside `route`, and `answer_test.go` expects both. Check: `internal/extauthz`'s tests pass
- [x] 3.2 `internal/gatewaylog`: `Register` and `Export` with design.md's rules, and a table test of records: none, a good one, no decision id, a bad UUID, a long model id, an unmatched one, and a failed write. Check: its unit tests pass, and no log line in them holds an attribute's value
- [x] 3.3 `cmd/authorizer/main.go` registers `gatewaylog` on the same server, and `cmd/authorizer/README.md` names the service. Check: `cmd/authorizer`'s wire test, and the locked "a report naming no decision", "a report naming a denied decision", "a report sent twice" and "a model id too long" pass
- [x] 3.4 Both config files get the `logging.otlp` block that task 0.1 ran, with `auro.decision_id`, and no comment names a variable with a dollar and braces. Check: the locked "the config" and AURO-7's "the two files agree" pass
- [x] 3.5 The end-to-end scenarios. Check: the locked "a plain call", "a streamed call", "a moved call", "a call to Model C", "the provider names no model", "a denied call", "the Authorizer can't take reports", "nothing sensitive in what the gateway sends" and "nothing sensitive in the Authorizer's log or the rows" pass
- [x] 3.6 A consequences line in ADR-018, that the gateway reports each allowed call's served model to the Authorizer over OTLP after the response, and one in ADR-021, for a second append-only table in `decisions`. Check: both lines name AURO-336

## 4. Close

- [x] 4.1 `make check` is green, and AURO-336's locked suites pass locally. So does AURO-8's suite, against the merge base with `develop`, because its caller-check gateway carries the new sink with no host it can reach (design.md, "Test strategy")
- [x] 4.2 The locked tests pass on CI
- [x] 4.3 `/self-review`. Done when its findings are fixed or logged in `deviations.md`
- [ ] 4.4 The final PR into `develop` archives the change, with `resolved-models` synced into `openspec/specs/`. Done when it's squash-merged

## 5. After the merge

- [ ] 5.1 DAE: once Thahsan, or whoever he names, has deployed `develop` with the Deploy workflow, make a model call. Whoever has DAE's Postgres terminal runs the hour's check query from `docs/data-model.md`. Check: the call has a `decisions.model_response` row with a resolved id, and the counts are posted on AURO-336
- [ ] 5.2 UAT: once a release branch carries this change and it's deployed, walk "a call on UAT". Check: both rows have a resolved id, and both ids and the decision rows' times are posted on AURO-336
- [ ] 5.3 Tell Sabesan the change is on `develop`, so AURO-332's `model_changed` trigger can become a locked test by amendment. Check: he's confirmed

## Follow-up tickets

- AURO-357: a scenario that the gateway's reports carry no `sub` or `oid`. The sink's `fields.remove` keeps them out, and no test fails without it (Piyal, #635).
- AURO-361: a cap on the records one export writes, the rest counted as rejected, so a large export can't hold a connection that decisions need (Piyal, #640).
- AURO-362: the SQLSTATE of a failed write in the Authorizer's log, with no value a record holds (Piyal, #640).
