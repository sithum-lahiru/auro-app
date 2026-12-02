# Tasks: AURO-193 update the approver's Teams card when an approval is decided outside it

Three sub PRs into `AURO-193/kasun/UpdateTeamsCard` (design.md, decision 7). Group 1, `-Contract`, merges first. Then group 2, `-Registry`, and group 3, `-Bot`, are each cut from the feature branch, and either can merge first. Group 4 goes straight on the feature branch. Then the final PR into `develop`. Kasun builds every group, and Thahsan approves each sub PR.

## 0. Before code

- [x] 0.1 `/tests-from-plan`, run by Thahsan once the plan merges into the feature branch. Done when `scripts/check-locked-tests.sh auro-193-update-teams-card` passes on the feature branch
- [x] 0.2 Comment on AURO-148 that both changes add queries to `internal/approvals/queries.sql`, and that whoever lands on `develop` second reruns `make generate`. Comment on AURO-192 that this is the Teams half of the same problem, with no shared files. Claude drafts the text, and Kasun posts it. Done when each is linked from the plan PR
- [x] 0.3 A spike on the SDK's activity update, thrown away afterwards, run from Kasun's laptop with the bot's credential, as AURO-29's task 0.3 was. On Priya Nair's account in the demo tenant, as she's in no scene of the 8 Dec demo (Thahsan, #489). If she doesn't have Auro Approvals, install it for her first. Then four updates: send a card and update it; send one, delete it through the SDK's activity delete, and update it; send one, delete the whole chat from Priya's account, and update it; then remove the app for her and update one more. Write each answer into `deviations.md`, status and Teams' error code, and what a successful update answers, including whether it holds an `id`. Put the app back for her afterwards. Don't turn on the tenant's "Users can delete messages sent by bots" policy, which would change what everyone there can do a week before the demo. Stop and amend if Teams can't edit the card, or a successful answer has no `id` (design.md). Check: four answers are written down before group 3 starts

## 1. The contract and the column (`-Contract`)

- [x] 1.1 `api/typespec/approvals.tsp` exactly as design.md's Interfaces, then `make generate`. Check: `api/jsonschema/CardUpdate.json` exists, `auro_models.generated` exports `CardUpdate`, and `ApprovalCard` and `RequesterNotice` are unchanged
- [x] 1.2 The migration in design.md's Interfaces, and `update_sent_at` in `docs/data-model.md`. Check: `make db-reset`, and the data-model scenarios pass
- [x] 1.3 `DueUpdates` and `SetUpdateSent` in `internal/approvals/queries.sql`, as design.md shows them, then sqlc. Check: sqlc accepts both
- [x] 1.4 Check: `make check` is green, and the locked suites for AURO-28 and AURO-163 still pass. Done when Thahsan has merged the sub PR into the feature branch

## 2. The registry (`-Registry`)

- [x] 2.1 `internal/approvals/update.go`: `UpdateWithin`, `CardUpdate`, `Updater`, `DueUpdates` and `UpdateSent`. Check: the unit tests for a full row, an expired row with no decider and `ClosedAt` its `expires_at`, and a second `UpdateSent` erroring
- [x] 2.2 The notifier's update pass, after the notices, with `updateRetry` as its own backoff, `ClosedAt` plus `UpdateWithin` checked before each send, and the `updates` and `update_sent` kinds of `approvals.tick_failed`. Check: the notifier scenarios, and the "updater with no sender" and "updates' backoff" unit tests
- [x] 2.3 `teamsbot.Client.UpdateCard`, posting to `/api/update-card` with the cards' token, timeout and error rules, and `notifier.Updater` set in `cmd/registry/config.go`. Check: the client's unit tests for 200, 404, 500 and a body that isn't a `CardDelivery`, and `config_test.go` wiring all three or none
- [x] 2.4 `cmd/registry/README.md`: `approvals.card_updated`, `approvals.update_failed`, the two new `error_kind`s, and the tick's fourth pass
- [x] 2.5 Check: `make check` is green, and the locked suites for AURO-28, AURO-30, AURO-163 and this change's approvals scenarios pass. Done when Thahsan has merged the sub PR into the feature branch

## 3. The bot (`-Bot`)

- [x] 3.1 `Chat.update_card` and `NotReachable`'s `no-such-card` in `chat.py`, and the real `Teams.update_card` in `teams.py`, through the SDK's activity update, mapping the answers task 0.3 recorded. Check: the "how Teams refuses" unit test uses task 0.3's statuses and codes
- [x] 3.2 `card.decided` and `_facts` take `ApprovalSummary | CardUpdate`. Check: the "no names" unit test, and AURO-29's card scenarios unchanged
- [x] 3.3 `update.py`: `POST /api/update-card` on the private app, with the notify token, `CardUpdate` validation, the 400s for status and refs, and no memory of updates. Check: the "Only the registry's token updates a card" and "A card shows its approval's outcome once it closes" scenarios
- [x] 3.4 The log lines hold only the notification id, `delivered`, reasons and error kinds. Check: "an update's canaries"
- [x] 3.5 `python/teams-bot/README.md`: the private listener's routes
- [x] 3.6 Check: `make check` is green, and the locked suites for AURO-29 and AURO-163 still pass. Done when Thahsan has merged the sub PR into the feature branch

## 4. The walkthrough

- [x] 4.1 `demo/northwind/WALKTHROUGH.md`'s "Pending, then approve": when Jordan approves from `/approvals`, his card changes to Approved with his name and no buttons within about 10 seconds (AURO-193). After the run, the registry's log has no `approvals.update_failed`, and design.md's one-hour query returns no rows. Check: the line names AURO-193, and the beat's other pass marks are unchanged
- [ ] 4.2 Once a UAT cut carries this change, walk "approve in the console" on UAT, and record the result on AURO-193. Check: the comment is posted with the time the card changed

## 5. Close

- [x] 5.1 The locked tests pass on CI
- [x] 5.2 `/self-review`. Done when its findings are fixed or logged in `deviations.md`
- [ ] 5.3 `make migration-renumber`, then the final PR into `develop` archives the change, with its three deltas synced into `openspec/specs/`. Done when Thahsan has squash-merged it
