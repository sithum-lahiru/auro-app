# Tasks: AURO-158 seeded week and evidence pack

About 350 changed lines, committed on `AURO-158/kishon/DemoSeedEvidence`, then the final PR into `develop`. The PDF doesn't count towards the 600.

## 0. Before code

- [x] 0.1 Thahsan and Chamika decide on the 8 hook rows and the 14 Copilot rows: keep, label or drop. They also say whether any should-do is in. Check: their answer is on AURO-158. If it's "drop", amend this plan before group 3
- [x] 0.2 The tech lead confirms T1. Check: mthahzan agreed on #405
- [x] 0.3 Agree how the PDF is made: by hand, or by a standard-library script. Check: the answer is on AURO-158

## 1. The week's clock

- [x] 1.1 `seed.sql`: the six working days on Ottawa dates, each row keyed to a weekday as design.md's table has it, the hashed time, the new ids, and the pack's `period_start` from the first working day. Check: the "working week", "Sunday morning", "same figures on any weekday" and "same on every reset" unit tests pass, and so does AURO-63's locked folder

## 2. The Applicant helper for Maya

- [x] 2.1 `seed.sql`: the searches and Thursday's held update for Maya, with its approval, approver and notification, no token, and the retry. Check: the two Applicant helper unit tests pass, and so do AURO-63's locked folder and `make check`

## 3. The hook and Copilot rows

- [x] 3.1 `seed.sql`: apply 0.1's answer, "Illustrative:" on every hook and Copilot row, and Thursday's deny as the helper's for Maya, and update the figures in design.md and the weekday unit test if they change. Check: AURO-63's "the week has each entry point" still passes

## 4. The pack

- [x] 4.1 Rebuild the PDF from the database after `make db-reset`, as `privacy-act-starter.pdf`, and remove the old sample from the repo. Check: the two walkthrough scenarios pass
- [x] 4.2 Put the new `storage_key` and `sha256` in `seed.sql`, and update the Scene 5 comment. Check: AURO-64's locked evidence test passes
- [x] 4.3 `docs/DEPLOYMENT.md`: steps 11 and 13 copy the new file and say the copy runs again whenever the pack changes. "Adding evidence packs to the running DAE" gets the new key and hash, and a statement that points DAE's row at them. The reset table in "Resetting UAT" drops "the sample pack" for "the evidence pack". Check: the commands copy and print the seed's hash on a laptop's Docker volume
- [x] 4.4 Ask Kasun to drop "sample" from WALKTHROUGH step 15 in AURO-123, and to agree the wording of step 13 and of the reset table, both in UAT's sections. Check: his answer is on AURO-158

## 5. Close

- [x] 5.1 `make check`, AURO-63's and AURO-64's locked folders run by hand, then `/self-review` and the final PR into `develop`. That PR archives this change and adds the "(unit test)" line to `demo-environment`'s Purpose
- [ ] 5.2 Before each environment's reset, copy the new PDF into its `evidence-packs` volume and check the printed SHA-256 against the seed's. DAE's row follows design.md's rollout step 2. Check: both copies' hashes are on AURO-158
- [ ] 5.3 After DAE's update and a UAT release with a reset, on a frozen branch that carries AURO-63, `/evidence` downloads the new file. Check: the result is on AURO-158
