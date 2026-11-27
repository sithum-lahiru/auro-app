# Tasks: AURO-41 the Audit trail screen

About 500 changed lines. If it stays under 600, it's direct commits and one final PR. If not, groups 1 and 2 are two sub PRs, in this order.

## 0. Before code

- [x] 0.1 Thahsan approves the plan PR, and answers "I'm not sure about". Check: his approval is on the PR. His answers came with his first review of #448, and are in design.md
- [x] 0.2 Merge `develop`, and see whether AURO-39's #440 or AURO-40's panel has landed. Check: the two Views import from wherever `ResultChip`, `didWhat` and the identity labels live on `develop` that day

## 1. The range (first)

- [x] 1.1 `shared/components/ui/SegmentedControl`, on React Aria's `RadioGroup`, with its tests, exported from the index. Check: the "one of four" and "a choice by keyboard" tests pass
- [x] 1.2 `search-params.ts` and `routes/decisions.tsx`: `range`, validated, with `30d` and a bad value dropped from the URL. Check: the "a bad range" test passes, and the existing "a bad value" test still does
- [x] 1.3 `DecisionFilters` with the range and the Entry point label, `use-decisions-list-query.ts` taking `from` and keeping the last rows as placeholder data, and `DecisionListSection` holding the clock reading, retaking it on focus, and wording its empty state from the range. Check: the "a shorter range", "a range left open", "a focus in the same minute", "nothing in the range" and "the default range" tests pass
- [x] 1.4 `DecisionsScreen`: the header's line and the disabled Export to SIEM. Check: the "header" test passes

## 2. The table and the panel (second)

- [x] 2.1 `DecisionTable`: Entry point after Did what. Check: its test names the six columns in order
- [x] 2.2 `DecisionDetailView` and `DecisionDetailSection`: the short id as the title, and the five rows of design.md, decision 7, above the approval's rows and the earlier records. Check: the "five rows" test, with the entry point in Request's line, and the "two decisions made together", "no rule", "no hash yet" and "chained" tests pass, and "the pending approval in context" still does
- [x] 2.3 `console/e2e/direct-loads.spec.ts`: `/decisions?range=24h&result=deny`, and the two existing checks that find the filter by the name Source now find Entry point. Check: the "a shared link with a range" scenario passes as a direct load, in `make e2e`

## 3. Close

- [x] 3.1 By hand on `make up`: the screen in light and dark beside the mockup, and a keyboard pass. Check: screenshots on the final PR
- [x] 3.2 `/self-review`, then the final PR into `develop`, to Thahsan, which archives this change
