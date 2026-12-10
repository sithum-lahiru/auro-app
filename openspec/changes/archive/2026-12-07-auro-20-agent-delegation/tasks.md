# Tasks: AURO-20 an agent never gets more than the person it acts for

Two sub PRs into `AURO-20/thahsan/AgentDelegation`: group 1, `-Adr`, then group 2, `-Client`, each cut from the feature branch, in either order. Group 3 goes straight on the feature branch. Then the final PR into `develop`. Thahsan builds every group, and Sabesan approves each sub PR and the final PR.

## 0. Before code

- [x] 0.1 `/tests-from-plan`, run by Sabesan once the plan merges into the feature branch. Done when `scripts/check-locked-tests.sh auro-20-agent-delegation` passes on the feature branch
- [x] 0.2 A spike, thrown away afterwards, on both IdPs.
  - On a laptop stack, set the device grant attribute on `intake-agent` by hand in Keycloak's admin console. Run the device grant with `curl` as `intake-agent` with the laptop secret, and sign in as `maya.chen`.
  - On the demo tenant, with Piyal, first run (3 Dec): public client flows allowed, and the delegated `Gateway.CallForUser` added with admin consent. The device code was refused and the password grant wasn't, so public client flows went back off and the plan amended (`-EntraSignIn-Plan`). `deviations.md` records it.
  - On the demo tenant, with Piyal, second run: add the redirect URI `http://localhost` under Mobile and desktop applications on the intake agent app, keep public client flows off, and keep the delegated `Gateway.CallForUser`. All three stay, and task 3.1 records them. Get a browser sign-in token as Maya with azure-identity's `InteractiveBrowserCredential`.
  - In the same run, post a password-grant request for the app as Maya, with her password read without echo, and confirm it's refused with `AADSTS7000218`. If a token comes back, stop and amend.
  - Agree the order with Kasun and Piyal first: AURO-210's walk adds a certificate to the same app.

  For each token, write into `deviations.md` which claims it carries: `azp`, `sub` or `oid`, `sid` or `scp`, `aud` and `idtyp`. Write the claim names, never their values. Write what refuses ROPC and the `AADSTS` code it gave. Stop and amend if either token lacks its deployment's delegation claim, or names someone other than the intake agent in `azp`. Check: all three answers are written down before group 2 starts
- [x] 0.3 File the three follow-ups ADR-035 names that have no ticket yet, as Todo tickets with no sprint: the person's own group claims when an agent acts for them, console sign-in refusing an identity registered to an agent, and a gateway check on a token's lifetime. Thahsan files them, or asks an agent to. Done when all three are linked from the plan PR
- [x] 0.4 Settle how `ci-gates`' "a T2 plan needs the tech lead" is met when the tech lead wrote the plan. The same gate meets D-006 and AURO-211, which Sabesan also reviews. There are two ways, and either lands on `develop` before this change's final PR:
  - The gate accepts the plan's named reviewer when the tech lead is the author. That's AURO-220, "a named plan reviewer for every plan", whose plan is PR #518.
  - ADR-008 lists AURO-20 as an exception, where Sabesan's review stands in for the tech lead's.

  Done when this change's final PR can pass `approvals`

## 1. The ADR and the realms (`-Adr`)

- [x] 1.1 `docs/adrs/adr-035-identity-for-agents.md`, holding design.md's decision 1, in the ADR template's sections. Add it to `docs/adrs/README.md`'s list, and change the pack ADR 16 row from "Later, by 30 Nov" to ADR-035. Check: the README links ADR-035 twice, and the ADR names its five follow-ups
- [x] 1.2 The device grant attribute on `intake-agent` in `config/keycloak/auro-realm.json` and `auro-realm.dae.json`, exactly as design.md's Interfaces show it. Check: `gateway-auth`'s "the device grant" and "a real device authorization" pass, and AURO-8's "the realm files" still passes
- [x] 1.3 `docs/DEPLOYMENT.md`: a section, "Adding the device grant to the running DAE", beside AURO-8's by-hand steps. In Keycloak's admin console, realm `auro`, client `intake-agent`, turn on the OAuth 2.0 Device Authorization Grant, because DAE imports its realm file only once (its "Keycloak's realm" section). Give the check task 3.5 runs. Check: the section names the client and the grant, and links "Keycloak's realm"
- [x] 1.4 Check: `make check` is green, and the locked suites for AURO-8, AURO-114 and this change pass. Done when Thahsan has merged the sub PR into the feature branch

## 2. The intake agent (`-Client`)

- [x] 2.1 `settings.py`: `AURO_ACT_FOR`, `KEYCLOAK_DEVICE_URL` and `AURO_GATEWAY_PERSON_SCOPE`, as design.md's decision 5 and Interfaces say. A person's Entra settings don't need the certificate. Check: the "a missing setting for a person" and "acting alone is unchanged" unit tests
- [x] 2.2 `tokens.py`: `KeycloakPersonToken`, `EntraPersonToken`, and `source` choosing by `Settings.for_person`. Check: the "Keycloak's device grant", "the IdP asks the client to slow down", "no one finishes the sign-in", "Entra's browser sign-in" and "no browser to sign in with" unit tests
- [x] 2.3 `cli.py`: give `source` a `say` that writes one line to standard error. Check: the "canaries when acting for a person" unit test, and the existing canaries test unchanged
- [x] 2.4 `python/intake-agent/README.md`: acting for a person on a laptop and on UAT, the three settings, that each command asks for a sign-in, and that on UAT a browser window opens on the machine running the client. Check: the README names `AURO_ACT_FOR`, `KEYCLOAK_DEVICE_URL` and `AURO_GATEWAY_PERSON_SCOPE`
- [x] 2.5 Check: `make check` is green, including the intake agent's tests. Done when Thahsan has merged the sub PR into the feature branch

## 3. The demo tenant, DAE and the walkthroughs

- [x] 3.1 `deploy/entra/README.md`'s Northwind intake agent section: the `http://localhost` redirect under Mobile and desktop applications, public client flows off, the delegated `Gateway.CallForUser` with admin consent, that the password grant is refused with `AADSTS7000218` and the device code is never used, and what a person's token carries, as task 0.2 found them. Say that it still has no secret, and put the date in the table. Keep AURO-210's certificate lines beside them. Check: the section states each, with no ID or tenant value
- [x] 3.2 `demo/northwind/WALKTHROUGH.md`: the intake agent's beats for a person, with the settings and the sign-in as `maya.chen`. Check: the beats' pass marks name actor `intake-agent` and Maya Chen as the person
- [x] 3.3 Walk `intake-agent-client`'s "on a laptop stack, for Maya" and `gateway-auth`'s "a person's token from the device grant". Record the results on AURO-20. Check: the comment is posted
- [x] 3.4 Walk `intake-agent-client`'s "on UAT, for Maya", from a laptop against UAT. It needs no UAT cut, because nothing on UAT changes. Record the result on AURO-20. Check: the comment is posted
- [x] 3.5 On DAE, follow task 1.3's section. Thahsan does it, or whoever holds DAE's Keycloak admin login. Check: a device authorization request to DAE's device endpoint as `intake-agent`, with its secret read without echo, answers a user code

## 4. Close

- [x] 4.1 The locked tests pass on CI
- [x] 4.2 `/self-review`. Done when its findings are fixed or logged in `deviations.md`
- [x] 4.3 On AURO-4's branch, move TM-GW-2 and TM-AZ-8 to In place with this change's suite as the evidence, point TM-GW-3 at ADR-035 as Planned, and add ADR-035 to TM-GW-10's references. Add a row for device-code phishing: a person's token from a phished device-code sign-in looks genuine at the gateway, so the mitigations are the IdP's: the tenant blocks the device code, or the IdP authenticates the client that starts it, as Keycloak does. Check: AURO-4's threat-model spec still validates
- [ ] 4.4 The final PR into `develop` archives the change, with its three deltas synced into `openspec/specs/`. It also corrects `intake-agent-client`'s Purpose, which says the client acts for no person. Done when Thahsan has squash-merged it
