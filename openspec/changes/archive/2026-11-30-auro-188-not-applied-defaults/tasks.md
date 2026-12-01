## 1. The count (one PR, under 600 lines)

- [x] 1.1 Add `AND origin = 'auro_default'` to `not_applied` in `PolicyCounts` (`internal/registry/queries.sql`), then `make generate`. Check: `queries.sql.go` changes only that line, and `make check` passes
- [x] 1.2 The "a custom policy not applied" test in `internal/registry/counts_test.go`. Check: it fails with the filter removed, and the other counts tests pass unchanged

## 2. Close

- [x] 2.1 `/self-review`, the fidelity and adversarial agents, and the final PR into `develop`, which archives this change
