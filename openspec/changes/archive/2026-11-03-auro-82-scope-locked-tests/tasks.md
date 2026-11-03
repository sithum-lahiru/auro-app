# Tasks: AURO-82 scope locked tests to their change

One group under 600 changed lines, committed directly on `AURO-82/mthahzan/ScopeLockedTests`.

## 1. CI and ADR

- [x] `ci.yml`: a step names the change once, and the Go and Python steps run only `tests/acceptance/<change>/`, each skipping when the folder has no file in its language
- [x] ADR-008: the locked-tests bullet, a consequence and an alternative
- [x] The walkthrough in design.md passes, and actionlint is green

## 2. Close

- [x] `/self-review`, then the final PR into `develop` archives this change
