# Deviations: AURO-185 more Northwind staff, a residency deny and varied Copilot reads

- **Low.** Task 1.1 was built on 10 Dec, before AURO-146 reached `develop`, where tasks.md says the build starts after it. 1.1 changes only `config/keycloak/`, and AURO-146's final PR, #589, changes nothing there. Task 0.2 still merges `develop` in once AURO-146 lands, before 1.2 touches `seed.sql`.
- **Low.** AURO-8's locked suite doesn't fully pass, for reasons outside this change. It was run for task 1.1 on 10 Dec, in WSL against Docker Desktop.
  - Its four realm scenarios pass, including a real Keycloak import and a real token through the gateway. `make up` imported all six users.
  - Seven subtests fail on files this change doesn't touch, because later changes rightly altered what AURO-8 locked:
    - AURO-114's `gateways.mcp`, with no extAuthz or metadata, and the gateway's second published port
    - AURO-210's `model-c` among the virtual models
    - an approval token answering `approval_invalid`, now that approvals exist, where AURO-8 wanted `unavailable`

    CI runs only a change's own suite, so these fail on `develop` too.
  - `a_valid_token` failed once, when the gateway couldn't fetch the test's JWKS, then passed twice on a rerun.
  - For task 4.1 on 11 Dec, six subtests failed for the reasons above, and none for any other. The JWKS fetch failed `a_bad_token` and `no_client_in_the_token`. On a rerun, `a_bad_token` passed, and `no_client_in_the_token` passed two times in three. AURO-63's, AURO-64's and AURO-146's suites all passed.
- **None, for task 0.2.** On 11 Dec, `develop` was merged in at 9d5b29e, with AURO-146's #589 (ec1f3fc). The ids, the residency rule's policy, the pack's name and the figures match design.md:
  - `…0008` to `…000a` are free. The seed's principals end at `…0006`, and #579's Claude (`…0007`) isn't on `develop` yet, so design.md's answer on merge order still holds.
  - `pii-stays-in-canada` is in `approved-models`, at position 2.
  - The pack is `northwind/policy-evidence-pack.pdf`.
  - `evidence-pack.py`'s gateway line is `(24, 1, 7)`, so the residency deny makes it `(24, 2, 7)`.
  - Row `1314` is free, because the seed's slots are 1 to 7, 10 and 11.
- **Low.** AURO-146 added `demo/northwind/upgrade-0.2.0.sql` and `downgrade-0.1.0.sql`, which move a running DAE or UAT to its packs without a reset. This change adds no script like them. Its rows reach UAT only through a reset, and DAE only when its database is rebuilt, as design.md's rollout says. After that reset, `upgrade-0.2.0.sql` refuses and changes nothing, because the rows are no longer the 0.1.0 seed's.
- **Low.** Task 1.2 changed a second principal count in `ruleset_test.go` that tasks.md didn't name. "a registry with no applied apply" wanted the seed's six principals, and now wants nine. It's in the same file, and it counts the same rows as `:211`.
- **Low.** Two locked suites don't run on native Windows, for reasons outside this change. On 11 Dec:
  - AURO-64's tests failed only at cleanup, because Windows can't delete a temporary `evidence` directory that's still open. Built for Linux and run in WSL, the whole suite passed, which is task 3.2's check.
  - AURO-146's harness builds `cmd/authorizer` without `.exe`, so Windows can't run it. With Go 1.27.4 installed in WSL, the whole suite passed there.
- **Low.** Task 3.3's DAE section does a little more than tasks.md says. Besides "a running DAE keeps its pack until its database is rebuilt", its step 1 now says where to get AURO-146's file: `git show ec1f3fc:…/policy-evidence-pack.pdf`, because this change removes it from the checkout. Otherwise "as in step 11" would copy the `-2` file, which the section's rows don't name. The command gives `5cb51db2…`, the hash those rows hold.
- **Low.** Task 4.1's `make check` failed `internal/db`'s "the Northwind seed loads" on row `1314`, a unit test tasks.md didn't name. It wants each seeded reason to name its policy by name, as "in Northwind access" does. Row `1314` names it by key, "in approved-models", because design.md and the spec delta want the Authorizer's text word for word, and the Authorizer writes the key. The check now accepts the name or the key. It still refuses a reason that names neither, and its other clauses are unchanged.
