# Tasks: AURO-150 the intake agent's demo client

Three stacked sub PRs into `AURO-150/sabesan/IntakeAgent`, each under 600 changed lines excluding `uv.lock`, then the final PR. Each sub PR carries its own tests, so none merges untested code.

## 0. Before code

- [ ] 0.1 Ask Thahsan the four questions in "I'm not sure about" on Thu 19 Nov, apart from the plan PR: Friday's DAE check or a laptop stack, a tunnel or a container for DAE, AURO-132 or AURO-29 in `release-0.2.0`, and a sixth workspace member (`models` is one). Record his answers in `design.md`. If Friday's check moves, change AURO-150's "Done when" in Plane to match. Answered on #376 on 19 Nov and recorded in `design.md`: a laptop stack on Friday, so the Plane line still changes. Not done at the final PR: the questions are answered, but the Plane line isn't changed yet. Sabesan changes it with Chamika by Wed 25 Nov, before the 26 Nov freeze, and notes it on AURO-150 (Thahsan, #404)
- [ ] 0.2 Tell Chamika, for DM-004: in the fallback no person is acted for, so Jordan's card and the console show the intake agent alone, not Maya. Not done at the final PR: Sabesan tells Chamika by Wed 25 Nov, before the 26 Nov freeze, so DM-004's fallback lines don't name Maya, and notes it on AURO-150 (Thahsan, #404)

## 1. The client (`AURO-150/sabesan/IntakeAgent-Client`, then `AURO-150/sabesan/IntakeAgent-Session`)

Planned as one sub PR of about 400 lines. Tasks 1.1 to 1.3, built first, measured 467 on 19 Nov, so task 1.4 is a sub PR of its own, `-Session`, on top of `-Client`. The task numbers don't change.

- [x] 1.1 On a laptop stack (`make up`, `make db-reset`), in one session with the intake agent's Keycloak token: send `notifications/initialized` once, and record the gateway's answer and whether a decision row appears. Then capture the three replies, `search_cases` allowed, `send_case_file` denied and `update_case` pending, as design.md's "Fixtures from a real gateway" says, with the fake approval ID. Check: the notification's answer is in `design.md`, and the fixtures hold no real approval ID, token or client ID. Done on 19 Nov, with a sixth reply from an Authorizer with no rules; `-Client` adds the fixtures
- [x] 1.2 `python/intake-agent/`: `pyproject.toml` with the two pins and the `auro-intake-agent` script, and `python/pyproject.toml`'s four lists and two comments, so `make check` lints and tests the member, and one `COPY python/intake-agent/pyproject.toml intake-agent/` line in each of the four Python Dockerfiles. Then `uv lock`, and the member in `python/CLAUDE.md`, the root `CLAUDE.md` and `README.md`. Check: `uv.lock` gains the member and no new package, and CI's `images` job, which the Dockerfiles' change starts, builds the four Python images
- [x] 1.3 Settings from the environment, and the two token sources behind one interface, with their tests
- [x] 1.4 `-Session`, about 250 lines. The MCP session: the handshake, the session ID, the notification's answer ignored, reading plain JSON and event streams, and the five outcomes, with their tests on 1.1's fixtures. Check: `make check` passes

## 2. The beats (`AURO-150/sabesan/IntakeAgent-Beats`, about 300 lines)

- [x] 2.1 The four commands, `search`, `send`, `update` and `retry`, each with its expected outcome and rule, `AURO_APPROVAL_ID` on `retry` only, the printed words and exit codes, with the beat, unexpected-outcome, leftover-approval, retry, missing-setting and canary tests. Check: `make check` passes
- [x] 2.2 `python/intake-agent/README.md` for the presenter: where the certificate and values file come from, the variables, loading them with `set -a`, the four commands and what each prints, the 15-minute window, when `retry` stays pending, waiting until the approval it printed is approved, then setting `AURO_APPROVAL_ID` to it with `read -r` (never before, since that records a deny), and that a new ID means a new request went to the Finance lead, because the first was denied, ran out or was used, what to do when `update` goes straight through (the case was updated and the leftover used, so `update` again now holds), what a third run does, and the rehearsal rule on beat 3. The rule covers both leftovers: finish beat 3; an approval nobody answered lasts a day, so deny it in the inbox; one approved but never used lasts 15 minutes and isn't in the inbox, so run `retry` to use it up, or wait. A pre-demo checklist clears both after the last rehearsal on Mon 30 Nov, a day before the demo, unless a UAT reset runs in between

## 3. Walkthroughs

- [x] 3.1 Fri 20 Nov: "on a laptop stack", as 0.1 settled it. Check: the results and the four decision rows are on AURO-150. Done on 20 Nov from #392's head (`bf5da8c`): allowed, refused, pending, then allowed after Jordan approved, all four rows with actor `intake-agent` and no person
- [x] 3.2 Mon 23 Nov, after AURO-122's tasks 5.1, 5.2 and 5.3, and with AURO-132's inbox in `release-0.2.0`: "on UAT". Check: the results and rows are on AURO-150 and AURO-122. Done on 23 Nov from `f40e624`, on `hotfix-0.2.1`, with the Entra certificate token: allowed at 11:36 UTC, refused naming `case-files-stay-in-the-agency` at 11:40, pending at 11:43, then allowed at 11:45 after Jordan approved, all four rows with actor `intake-agent` and no person. The intake agent app lists no client secret, only the fallback certificate

## 4. Close

- [ ] 4.1 Merge `develop`, then `/self-review`, then the final PR into `develop`, which archives this change
