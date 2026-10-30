# AGENTS.md

Read [CLAUDE.md](CLAUDE.md) first. It holds the repo map, commands, hard rules, and the branch and PR rules. Each area also has its own file: [console/CLAUDE.md](console/CLAUDE.md), [internal/CLAUDE.md](internal/CLAUDE.md) and [python/CLAUDE.md](python/CLAUDE.md).

Decisions and their reasons are in [docs/adrs/](docs/adrs/README.md). The review standard is [docs/REVIEWING.md](docs/REVIEWING.md).

## Commit messages

Use Conventional Commits: `type(scope): summary`, such as `feat(console): add approvals inbox`. Types are `feat`, `fix`, `docs`, `test`, `refactor`, `chore` and `ci`. Scope is optional.

PR titles use the same format with the Plane ticket ID as the scope, such as `feat(AURO-42): add approvals inbox`.
