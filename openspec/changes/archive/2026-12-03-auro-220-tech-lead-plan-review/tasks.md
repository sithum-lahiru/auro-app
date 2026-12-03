# Tasks: AURO-220 plans need a named plan reviewer

One group of about 100 changed lines, committed directly on `AURO-220/thahsan/TechLeadPlanReview`, then the final PR into `develop`.

## 0. Before code

- [x] 0.1 Sabesan or Piyal approves the plan PR. Check: their approval is on the PR. Sabesan approved #518 on 2 Dec at `71066181`, and his review's housekeeping and the `CLAUDE.md` line are in the next commit
- [x] 0.2 Thahsan sets the `PLAN_REVIEWERS` repository variable to `mthahzan,piyal-madusanka,sabesan31`, before the final PR opens. Check: `gh variable list` shows it. Set on 2 Dec, and all three logins are org members in GitHub's case

## 1. The gate and its docs

- [x] 1.1 `scripts/ci/check-approvals.sh` and the `env` line in `ci.yml`, as design.md's rules: the list built once and passed with `--argjson`, a failure when `PLAN_REVIEWERS` is empty, a failure on T2 naming both variables when `TECH_LEAD` isn't on the list, rule 2 for every plan, rule 3 for T2 plans someone other than the tech lead opened, the pass log, and the header comment. Check: `bash -n` and `actionlint` pass, and each walkthrough row in design.md gives its "After" column. Run on 3 Dec against the real PRs: all seven rows match, and so do a newline-separated list, an unset `TECH_LEAD` (fails on T2, ignored on T1) and the real repository variables
- [x] 1.2 The docs in design.md's "The docs": ADR-007's flow step 3, ADR-008's gate row and the text under its table (the variable, why it isn't a file, and no branch protection), `CONTRIBUTING.md`'s tier table, step 2 and `approvals` row, the line in `.claude/skills/plan-review/SKILL.md` on where plans go, and `CLAUDE.md`'s T2 row. Check: each states the rules in the ci-gates delta, in the same words. Done on 3 Dec, and a search of CLAUDE.md, CONTRIBUTING.md, docs/REVIEWING.md, the ADRs, skills, agents and PR template finds the old rule only in ADR-008's past exceptions
- [ ] 1.3 `make check`, `/self-review`, and the final PR into `develop`, which archives this change. Check: CI is green, and the `approvals` log names the plan PR's reviewer
- [ ] 1.4 Thahsan tells the team about the list before the final PR merges, Kasun and Kishon especially, since they aren't on it. Check: the note is linked on AURO-220

## 2. After the merge

- [ ] 2.1 Someone on the list approves AURO-4's plan PR #124, before AURO-4's final PR. Check: its approval is on #124
- [ ] 2.2 AURO-20's task 0.4 names this change as the way it's met. Check: AURO-20's final PR passes `approvals`, and its log names Sabesan on #514
