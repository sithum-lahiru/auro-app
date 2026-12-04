# Deviations: AURO-184 a sturdier notifier tick

Task 0.3's baseline, 4 Dec: `TestOneNotifierHoldsTheLock -count=50` failed 0 of 50 runs in WSL, on code the same as `develop`'s, as a Linux test binary cross-compiled on Kasun's laptop. The race shows only on CI's runners, as the ticket found: 2 of 4 runs there, and 5 of 5 passes locally. So task 1.1's clean `-count=50` shows the rewritten takeover subtest doesn't flake. Decision 1 itself is proven by "a tick whose context ended keeps the lock", which takes the bad path on every run, and then by CI.

Task 2.1, 4 Dec, on Kasun's Windows laptop:
- **The locked suites.** The Go suites of AURO-28, AURO-163 and AURO-193 pass, all six packages, run with `-p 1`. With every package at once, AURO-193's `datamodel` timed out starting its Postgres container. The Python suites pass except AURO-163's `test_maya_is_approved` and `test_maya_is_denied`. AURO-186 reworded those messages, and the `teams-bot` spec records that the two fail when run by hand.
- **`make check`.** The console, generated, breaking, deploy and Python checks pass, apart from `connect`'s `test_the_example_loads_and_ends_with_the_catch_alls`. That one fails on Windows only, because a POSIX path is written with backslashes, and CI's Linux `python` job passes it. `go vet` and `golangci-lint` pass. In `go test ./...`, `internal/api`'s `TestEvidenceDownloadRowFailureIsNotAFileFailure` and `internal/evidence`'s `TestFile` fail on Windows only, and both pass in WSL. `internal/approvals` hit `go test`'s 10-minute limit while every package ran at once. On its own, it passes in 262 seconds with this whole change.

Task 2.2, 4 Dec, on `make up` with `make run-registry` and the README's stub bot on port 9099:
- Jordan approved an approval acting for Maya at 19:17:06 (T), with the bot down.
- The notice's nine tries failed as `unreachable`, with `retry_in` of 3s, 6s, 12s, 24s, 48s, 1m36s, 3m12s and 5m0s. The ninth, at 19:28:29, gave 2m36.79s, which holds the next try at T+14:00. fce60ca, after the walk, rounds `retry_in` to the second, so the same line now reads 2m37s. Cards and updates print as before.
- The stub started at 19:30. The held try reached it at 19:31:09, on the first tick after T+14:00, with `status` approved and `retryExpiresAt` T+15:00. The registry logged one `approvals.told`, with `delivered` true.
- A first attempt was thrown away: the stub started at T+3, so an ordinary retry reached it first.

- **Low.** This change adds eight subtests to `internal/approvals`, each with its own Postgres container. In CI, on AURO-74's `-Snapshot` run of 4 Dec, the package took 339 seconds of the 600 allowed. The new subtests should add 30 to 50 seconds there. On Windows, under `make check`'s load, it now passes 600. If it nears the limit in CI, the fix is to share a container across `dbtest`'s databases, or raise `-timeout`. Either is its own ticket.
