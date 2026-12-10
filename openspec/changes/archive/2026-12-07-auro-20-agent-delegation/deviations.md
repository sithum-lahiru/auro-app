# Deviations: AURO-20 an agent never gets more than the person it acts for

- **Low. Task 1.2 also rewords the `intake-agent` client's `description` in both realm files.** design.md's Interfaces add only the `attributes` block, but the description said the agent "gets tokens for the gateway with client credentials only", which the attribute makes untrue. It now says it uses client credentials when it acts alone, and the device grant when a person signs in to it (ADR-035). The two clients stay equal, so AURO-8's "the realm files" still passes.
- **Low. Task 1.4's check can't be met in full: six of AURO-8's locked subtests already fail on `develop`.** Five are the ones AURO-122's deviations name (19 Nov): "an approval token, before approvals exist", which AURO-30 made answer `approval_invalid`, and four that assume one gateway listener, which AURO-114's MCP listener and second port changed ("the block", both "the config" subtests, and "the services"). The sixth, "the routes", wants exactly `model-x` and `model-y`, and AURO-210 (#528) added `model-c`, as its proposal says. All six read `config/agentgateway/` or `compose.yaml`, which this change doesn't touch. Run on `-Adr` at `e853658d` on 3 Dec, after `develop` was merged in, AURO-8's other 33 subtests pass, including its whole Keycloak requirement, and this change's suite (13 of 13) and AURO-114's (29 of 29) pass whole.
- **Low. Group 2 is two sub PRs, not one, to stay under the 600-line cap.** Tasks 2.1 and 2.2 alone came to 689 changed lines, mostly unit tests. So `-Client` holds task 2.1, the Keycloak half of task 2.2 (`KeycloakPersonToken` and `source`), and the `say` that task 2.3 gives `source`, which `source` can't be called without. `-Entra`, stacked on it, holds the Entra half of task 2.2 (`EntraPersonToken` and `_browser`), task 2.3's canaries test and task 2.4, and ticks 2.2 and 2.3. Until `-Entra` merges, `AURO_ACT_FOR=person` on Entra stops with "Entra didn't issue a token.", because `source` still gives Entra the certificate's token source. No task, scenario or interface changes.
- **Low. Task 2.2's device grant doesn't take Keycloak's numbers on trust.** design.md says it waits `interval` seconds between polls and stops at `expires_in`. It also waits at least 1 second, so an `interval` of 0 can't send the secret back to back, never sleeps past the code's expiry, and uses RFC 8628's 5 seconds when Keycloak gives no interval. From the review of #545. It also stops after 15 minutes, whatever `expires_in` says, so a bad device answer can't keep it polling with the secret for longer, from the review of #561 (H2). Keycloak's defaults are 5 and 600, so nothing changes with them.
- **Low. Task 2.2's browser sign-in on Entra also bounds its requests to Entra.** design.md names only `timeout=120`, which bounds only the wait for the redirect. The credential also gets 30-second connection and read timeouts, the same as every other request the client makes, and no retries, since each retry would wait that long again and look like a freeze on stage. From the review of #546 (S1), logged after the review of #561 (H1). No task or scenario changes.
- **Low. design.md overstates what PKCE proves on Entra.** Its security notes say PKCE "binds it to the client that started the sign-in". PKCE binds the code to the program that started the sign-in, not to the app. The intake agent signs in as a public client, so any program on the person's machine that knows the tenant and its client ID gets the same token, and the gateway records it as the intake agent. From the review of #546 (F1). Nothing the plan decides changes: ADR-035's Consequences now say so, AURO-256 files the fix, and task 4.3's note for AURO-4 adds it as a threat.
- **Low. The intake agent's run command gains `--all-packages`,** in its README and in the walkthrough's line for tasks 3.3 and 3.4. `uv run --directory python auro-intake-agent`, from AURO-150, installs only the workspace root's tools, so on a fresh checkout it stops with "Failed to spawn: auro-intake-agent". Piyal found it on task 3.4's walk (7 Dec), and a fresh copy in a container showed the same, while `uv --directory python run --all-packages auro-intake-agent` worked, as the other Python READMEs already have it. No task or scenario changes.
- **Low. Task 4.3 leaves AURO-4 a task listing its rows, not the edited rows.** AURO-4's spec has an In place row cite something on `develop`, and every ADR its doc names exist, and neither this change's suite nor ADR-035 is on `develop` until this change's final PR merges. So AURO-4's `tasks.md` says how TM-GW-2, TM-AZ-8, TM-GW-3 and TM-GW-10 change, and gives the device-code phishing row and a row for AURO-256, for its recheck once this change merges, as AURO-28's rows were left. AURO-4's change still validates. The proposal's non-goal already has this change leave AURO-4 a note.
- **Low. Task 4.4's Purpose fix also drops "Demo 1's fallback" from `intake-agent-client`.** Its README already says the client was the fallback only until the Applicant helper called the case system's tools through the gateway on UAT, on 23 Nov. The new `agent-delegation` spec's Purpose is written too, because archiving leaves it as a placeholder.

## Task 0.2: the spike's answers

### Keycloak, on a laptop stack

Run on 3 Dec by Thahsan, on his laptop stack: Keycloak 26.8.2 with realm `auro` imported from `config/keycloak/auro-realm.json`. He turned on "OAuth 2.0 Device Authorization Grant" on `intake-agent` by hand in the admin console. Then he ran a throwaway script, kept outside the repo, that posted only `client_id` and the laptop secret, as design.md's `KeycloakPersonToken` will, and he signed in as `maya.chen` in a browser. The script printed claim names and yes or no checks, never a value. For comparison, it also took a client-credentials token as the intake agent alone. Afterwards he turned the grant off again, so the laptop's realm is back to what `auro-realm.json` says until task 1.2.

| Claim | The agent alone (client credentials) | Maya, through the device grant |
|---|---|---|
| `azp` | Present, the intake agent | Present, the intake agent |
| `sub` or `oid` | `sub`, no `oid` | `sub`, no `oid` |
| `sid` or `scp` | Neither | `sid`, no `scp` |
| `aud` | Present, holds `auro-gateway` | Present, holds `auro-gateway` |
| `idtyp` | Absent | Absent |
| Lifetime, `exp` minus `iat` | 300 seconds | 300 seconds |

The other claims, by name only:

- **The agent alone:** `acr`, `clientAddress`, `clientHost`, `client_id`, `email_verified`, `exp`, `iat`, `iss`, `jti`, `preferred_username`, `realm_access`, `resource_access`, `scope`, `typ`.
- **Maya:** `acr`, `auth_time`, `email`, `email_verified`, `exp`, `family_name`, `given_name`, `iat`, `iss`, `jti`, `name`, `preferred_username`, `realm_access`, `scope`, `typ`. Her `preferred_username` is `maya.chen`.

What follows for the plan:

- **Neither stop-and-amend condition holds.** Maya's token carries `sid`, the laptop's delegation claim, and its `azp` is the intake agent. So design.md's risk that "a Keycloak device-grant token might not carry `sid`" didn't happen.
- **On a laptop, `sid` alone separates a person's token from the agent's.** The agent alone also carries a non-empty `sub`, and neither token carries `idtyp`. That's what design.md's "a valid token" (no `sid`) and "a person's token" (with `sid`) already assume, so the locked suite's tokens have the shape Keycloak gives.
- **`aud` holds `auro-gateway` without a realm change,** from the client's existing "auro-gateway audience" mapper. So task 1.2 adds only the grant attribute, as design.md's Interfaces show.
- **Keycloak's defaults are the ones design.md names.** The device request answered with a 600-second lifespan and a 5-second interval, and both tokens last 300 seconds, decision 7's 5 minutes.
- **Maya's token also carries her `email`, `name`, `given_name` and `family_name`,** from the realm's default scopes. This change reads only `sub` from it for the person, so nothing changes. Nothing new may log a token's claims (ADR-022).

### Entra, on the demo tenant: first run

Run on 3 Dec by Piyal, on the demo tenant's Northwind intake agent app, with a throwaway script, kept outside the repo, that printed claim names and yes or no checks only. Before it, he allowed public client flows on the app and added the delegated `Gateway.CallForUser` with admin consent.

| Check | Answer |
|---|---|
| A device-code token as Maya | Refused, `AADSTS530035`: security defaults block the device code |
| A password-grant (ROPC) request as Maya | **Not refused.** A token came back |
| The app's own token, with its certificate | Still issued |

| Claim | Maya's password-grant token | The app's own token |
|---|---|---|
| `azp` | Present, the intake agent app | Present, the intake agent app |
| `sub` or `oid` | Both | Both |
| `sid` or `scp` | Both, and `scp` holds `Gateway.CallForUser` | Neither |
| `aud` | Present, the gateway API | Present, the gateway API |
| `idtyp` | Absent | `app` |
| `roles` | Holds `Gateway.Call` | Holds `Gateway.Call` |

What follows for the plan:

- **Stop and amend.** Security defaults block the device code, the flow the plan chose for Entra, and the public client flows it needs let the password grant through. Piyal turned public client flows back off on 3 Dec, which should refuse the password grant again. Nobody has run it since, and the second run checks it. The delegated permission and its consent stay. The amendment, `-EntraSignIn-Plan`, moves Entra to a browser sign-in with public client flows off (design.md's decisions 3 and 4), and task 0.2's second run checks it.
- **On Entra, a person's token names the person whatever grant issued it.** Maya's carries `scp` and `oid`, its `azp` is the intake agent app, and it has no `idtyp`.
- **`roles` holding `Gateway.Call` in Maya's token is expected.** She's assigned that role on the gateway API app, so Assignment required lets her get a token (`deploy/entra/README.md`). The gateway doesn't read `roles`, and `internal/identity` keeps only Auro's own roles.
- **The app acting alone is unchanged:** `idtyp` is `app` and there's no `scp`, so the gateway names no person. It carries `oid` and `sub` too, so on Entra those two can't tell a person's token from the app's. `scp` and `idtyp` do, which is what the gateway already checks.

### Entra, on the demo tenant: second run

Run on 4 Dec by Piyal, on the same app, after the amendment (#536) and once Kasun had agreed the timing, ahead of AURO-210's certificate walk. Before it, he added the redirect `http://localhost` under Mobile and desktop applications. Public client flows stayed off, and the delegated `Gateway.CallForUser` and its consent were left as they were. The throwaway script, kept outside the repo, printed claim names, yes or no checks and `AADSTS` codes only.

| Check | Answer |
|---|---|
| A browser sign-in as Maya, with azure-identity's `InteractiveBrowserCredential` | Token issued. Maya wasn't asked to register for MFA, and nothing was registered |
| A password-grant (ROPC) request as Maya | Refused: HTTP 401, `invalid_client`, `AADSTS7000218` |
| The app's own token, with its certificate | Still issued |

| Claim | Maya's browser sign-in token | The app's own token |
|---|---|---|
| `azp` | Present, the intake agent app | Present, the intake agent app |
| `sub` or `oid` | Both | Both |
| `sid` or `scp` | Both, and `scp` holds `Gateway.CallForUser` | Neither |
| `aud` | Present, the gateway API | Present, the gateway API |
| `idtyp` | Absent | `app` |
| `roles` | Holds `Gateway.Call` | Holds `Gateway.Call` |
| Lifetime, `exp` minus `iat` | 4,242 seconds | 3,900 seconds |

Both are version 2.0 tokens for the demo tenant. The other claims, by name only:

- **Maya:** `aio`, `azpacr`, `exp`, `iat`, `iss`, `name`, `nbf`, `preferred_username`, `rh`, `tid`, `uti`, `ver`, `xms_ftd`.
- **The app:** `aio`, `azpacr`, `exp`, `iat`, `iss`, `nbf`, `rh`, `tid`, `uti`, `ver`, `xms_ftd`.

What follows for the plan:

- **Neither stop-and-amend condition holds.** Maya's token carries `scp`, Entra's delegation claim, with `oid` and no `idtyp`, and its `azp` is the intake agent app. So the gateway names her by `oid`, as AURO-8's decision 4 has it.
- **A Mobile and desktop redirect needs no public client flows on this tenant.** That settles the question #536 left open, where one Microsoft page suggested a redirect needs them. The risk that Entra refuses a browser sign-in on an app that also holds a certificate didn't happen.
- **The password grant is closed again.** With public client flows off, Entra refused it with `AADSTS7000218`, as decision 4 expects. Task 3.1 records that in `deploy/entra/README.md`. The device code wasn't tried again: the first run found that security defaults already block it.
- **Maya wasn't asked to register for MFA,** so design.md's risk to the 8 Dec demo's sign-in as her didn't happen.
- **Both lifetimes are within decision 1's 60 to 90 minutes for Entra (point 7):** about 71 minutes for Maya's token and 65 for the app's.
- **Maya's token also carries `name` and `preferred_username`,** as her Keycloak token does. This change reads only `oid` from it for the person, so nothing changes. Nothing new may log a token's claims (ADR-022).
