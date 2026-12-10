# Deviations: AURO-254 a deadline on the notifier's card pass

Task 2.1, 10 Dec, on Kasun's laptop. `internal/approvals`, `internal/registry`, `internal/teamsbot`, the lints, the generated files and the console pass in `make check`. AURO-28's, AURO-163's and AURO-193's locked Go suites pass, and so do AURO-193's locked Python tests.

- **Low.** `make check` isn't green on Windows. Four tests fail there, none in code this change touches:
  - `internal/api`'s `TestEvidenceDownloadRowFailureIsNotAFileFailure` can't delete a temp file that's still open. It passes on Linux in WSL.
  - `internal/evidence`'s `TestFile` can't make a symlink without the privilege. It passes on Linux in WSL.
  - `connect`'s `test_the_example_loads_and_ends_with_the_catch_alls` expects `/` in a path, and `test_a_proxy_in_the_environment_never_carries_a_loopback_call` fails too. This branch doesn't change `python/`.

  On the first run the console's vitest also timed out starting six workers, and passed on the second. The final PR's CI runs `make check` on Linux.
- **Low.** AURO-163's locked `test_maya_is_approved` and `test_maya_is_denied` fail. They have failed on `develop` since AURO-186 (#434) reworded the requester's notice, as AURO-186's design.md says they would. This branch changes nothing they run, so they fail the same way on `develop`, and they aren't design.md's stop-and-amend item. The other 21 locked Python tests of AURO-163 and AURO-193 pass.
