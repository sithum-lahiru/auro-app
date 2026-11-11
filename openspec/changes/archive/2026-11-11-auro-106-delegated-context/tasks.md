# Tasks: AURO-106 `delegated` in the request context

Commits straight on `AURO-106/sabesan/Delegated-Context`, with no sub PR: about 20 lines need only one code review, the final PR into `develop` (Thahsan, #152). Sabesan does every step. Thahsan reviews this plan. The final PR is a straightforward T1, so a peer reviews it, as Thahsan's review policy says.

Done when: on `develop` before AURO-19's group 3, around Mon 16 Nov.

## 1. The schema (Sabesan; committed on the feature branch)

- [x] `packs/auro.cedarschema`: `delegated: Bool` in `request_context`, with its comment
- [x] `packs/packs_test.go`: the request context with `delegated` false validates, and without it fails; `vendor-agents-act-for-a-person` joins the demo's rules that validate
- [x] `make check` is green

## 2. Close (Sabesan; the final PR has peer review)

- [x] `/self-review`
- [x] The final PR into `develop` archives this change, then `develop` is merged into AURO-19's feature branch
