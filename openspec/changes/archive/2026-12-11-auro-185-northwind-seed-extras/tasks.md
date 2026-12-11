# Tasks: AURO-185 more Northwind staff, a residency deny and varied Copilot reads

About 350 changed lines, not counting the PDF. So these are direct commits on `AURO-185/kasun/NorthwindSeedExtras`, then one final PR into `develop`. The build starts once AURO-146 is on `develop`.

## 0. Before code

- [x] 0.1 Thahsan approves the plan PR, and answers "I'm not sure about". Check: his approval is on the PR
- [x] 0.2 Once AURO-146 is on `develop`, merge `develop` in. Then compare the ids, the residency rule's policy, the pack's name and the figures with design.md. Check: `deviations.md` records each difference, or none
- [x] 0.3 Raise a follow-up ticket for item 3, the routing row's wording, for after AURO-146, and link it from AURO-185. Kasun raises it. Check: AURO-185 links it
- [x] 0.4 Tell Piyal that the new staff take principal and identity `…0008` to `…000a`, after #579's Claude at `…0007`. Only this change rebuilds the PDF (Thahsan, #590). Check: Piyal has acknowledged

## 1. The staff

- [x] 1.1 `config/keycloak/auro-realm.json` and `auro-realm.dae.json`: the three users, as design.md's table has them. `config/keycloak/README.md`: the users table. Check: `make down && make up` imports the realm, and AURO-8's locked folder passes
- [x] 1.2 `seed.sql`: the three principals and identities, and the people comment. Add the three people to `ruleset_test.go`'s principals (`:98-101`), its identities by realm user id (`:117-120`) and its principal count (`:211`). Add the unit tests "the seed and the realms name the same people" and "the new staff approve nothing". Check: all pass, and so does AURO-63's locked folder

## 2. The week

- [x] 2.1 `seed.sql`: Copilot's interactions and reads, as design.md's table has them. Add the unit test "Copilot reads for six people". Check: it passes, and "the same figures on any weekday" passes unchanged
- [x] 2.2 `seed.sql`: row `1314`, the residency deny. Change the figures in "the same figures on any weekday" to 24, 2 and 7, and add the unit test "a residency deny", which compares the stored reason with the evaluated one. Check: both pass, "a working week in Ottawa" still passes, and `auro test-policy demo/northwind/cases.yaml` passes unchanged

## 3. The pack

- [x] 3.1 Set `evidence-pack.py`'s gateway line to `(24, 2, 7)`, and its output to `policy-evidence-pack-2.pdf`. Rebuild with `python3 -I demo/northwind/evidence-pack.py`, then `git rm` AURO-146's file. Point `TestNorthwindWeek` at the new file. Check: its PDF subtest passes
- [x] 3.2 `seed.sql`: the pack's new `storage_key` and `sha256`, and the pack's comment. Check: AURO-64's locked evidence test passes
- [x] 3.3 `docs/DEPLOYMENT.md`: steps 11 and 13 copy the new file. "Adding evidence packs to the running DAE" says a running DAE keeps its pack until its database is rebuilt. `demo/northwind/WALKTHROUGH.md` step 16 gains a line: the first UAT reset after AURO-185 prints 3 more `registry.principal` and `registry.principal_identity` rows and 1 more `decisions.decision`, recorded on AURO-185 as the new baseline, as AURO-210's line does. Check: the commands copy the file into a laptop's Docker volume and print the seed's hash

## 4. Close

- [x] 4.1 `make check`, then AURO-63's, AURO-64's, AURO-8's and AURO-146's locked folders, run by hand. Then `/self-review`, and the final PR into `develop`, which archives this change
- [ ] 4.2 Before UAT's next reset, copy the new PDF into its `evidence-packs` volume and check the printed SHA-256 against the seed's. Do the same on DAE before its database is next rebuilt, as design.md's rollout step 2 says. Check: each copy's hash is on AURO-185
- [ ] 4.3 After a UAT release with a reset, `/evidence` downloads the new file, and `/decisions` shows Wednesday's Model E row. Check: the results are on AURO-185
