# Design: AURO-185 more Northwind staff, a residency deny and varied Copilot reads

## Interfaces

No TypeSpec or `.proto` change.

## Data changes

Seed rows, two realm files and one static file. There's no migration or backfill. Everything here is written against the seed as AURO-146 leaves it, so `pii-stays-in-canada` is in `approved-models` and the pack is `northwind/policy-evidence-pack.pdf`.

**The staff.** The new staff take the ids after AURO-212's Claude (`…0007`).

| Key | Name | Principal | Identity | Realm user id |
|---|---|---|---|---|
| `sam.okafor` | Sam Okafor | `5eed0100-…-0008` | `5eed0200-…-0008` | `a0000000-…-0004` |
| `lena.ortiz` | Lena Ortiz | `5eed0100-…-0009` | `5eed0200-…-0009` | `a0000000-…-0005` |
| `arjun.mehta` | Arjun Mehta | `5eed0100-…-000a` | `5eed0200-…-000a` | `a0000000-…-0006` |

- **The realm users.** They're like the other three:
  - an email of `<key>@northwind.example`
  - the password `northwind-dev`, or `KEYCLOAK_DAE_USER_PASSWORD` in the DAE file
  - no `realmRoles`
- **The identities** are under the seed's issuer, as Maya's are.
- **No group.** They get no `group_member` row, so `finance-leads` stays Jordan alone, and no new person gets a Teams card.
- **The seed's comment** "People are the realm's three users" says six.

**Copilot's reads.** Still one read on each working day:
- At slot 6, provisional. At slot 7, confirmed 90 minutes on.
- With the same ids and the same reasons.
- Only the person, the resource and the label move.

| Day | For | Resource | Label | Result |
|---|---|---|---|---|
| Monday | `maya.chen` | `applicant-files` | `label-applicant-confidential` | flagged |
| Tuesday | `sam.okafor` | `policy-library` | `label-general` | allowed |
| Wednesday | `lena.ortiz` | `northwind-sharepoint` | `label-applicant-confidential` | flagged |
| Thursday | `jordan.blake` | `northwind-onedrive` | `label-general` | allowed |
| Friday | `arjun.mehta` | `northwind-onedrive` | `label-applicant-confidential` | flagged |
| Saturday | `priya.nair` | `northwind-sharepoint` | `label-general` | allowed |

The rules decide each row as before:
- **SharePoint and OneDrive declare no class,** so the file's label decides:
  - `no-pii-reads-by-vendor-agents` flags a personal-information label.
  - `vendor-agents-read-for-a-person` allows an internal one.
- **On the person's side,** `staff-read-public-and-internal` covers every person, the new staff included.

**The residency deny** is row `1314`: Wednesday, slot 14, 270 minutes in.
- It's a `gateway` call by `intake-agent`, with no person: an `invoke` of `model-e` (`5eed0400-…-0010`) with `{pii}`, no route, `deny`.
- It wins `pii-stays-in-canada` (`5eed0700-…-000e`) in `approved-models`.
- Its reason is "Blocked by pii-stays-in-canada in approved-models: Personal information goes only to models hosted in Canada." That's the Authorizer's text, word for word, with the policy's key and the rule's own sentence.
- **A live call makes the same row.** The gateway asks the Authorizer before it picks a target, as AURO-210's locked "an unknown model" test shows. `model-e` is registered, so the call is denied before the missing target matters. So the row carries no "Illustrative:".
- The seed's other rows keep their wording. Item 3's follow-up covers that.

**The figures this gives.** The unit test pins them.

| | Allowed | Blocked | Sent for approval |
|---|---|---|---|
| Auro gateway | 24 | 2 | 7 |
| Live hook | 5 | 2 | 0 |
| Activity check | 3 | 4 | 0 |

There are 54 rows. Approvals don't change: 5 approved, 1 denied, 1 pending.

**The pack.**
- `evidence-pack.py`'s gateway line becomes `(24, 2, 7)`.
- The PDF is rebuilt under a new name, `northwind/policy-evidence-pack-2.pdf`. The old file stays in each volume, so a rolled-back seed still finds its own, as AURO-158 and AURO-146 did.
- The seed's `storage_key` and `sha256` change together, and so do `docs/DEPLOYMENT.md`'s steps 11 and 13.
- "Adding evidence packs to the running DAE" gains a line: a running DAE keeps its pack until its database is rebuilt.

## Test strategy

T1, so no locked tests.
- **Unit tests** in `internal/registry/northwind_test.go`:
  - the new figures
  - "Copilot reads for six people"
  - "a residency deny". It evaluates the call with the same snapshot `TestNorthwind` uses, and compares the result and the reason with the stored row's
  - the two staff scenarios, which read both realm files
- **Locked suites, run by hand,** because CI doesn't run an archived change's suite:
  - AURO-63's, for the week
  - AURO-64's, whose evidence test hashes the file
  - AURO-8's, which imports the realm on `make up`
  - AURO-146's, once it's on `develop`
- **The rules:** `auro test-policy demo/northwind/cases.yaml` passes unchanged.
- **By walkthrough:** the two existing "The demo pack matches the seed" scenarios, after `make db-reset`.

## Non-functional requirements

- **Privacy:** seeded rows hold metadata only (ADR-022). The names are fictional.
- **Security:** the new users have the laptop's known password, like the other three, and the DAE file takes its variable.
  - They can sign in, but with no role a session of theirs reaches nothing but `/api/v1/me`. Every other operation answers 403 `no-role` (`internal/api/middleware.go`), and the console shows its no-role screen. That's the control.
  - It matters on DAE, where the three share `KEYCLOAK_DAE_USER_PASSWORD` with the others.
- **Performance, accessibility:** N/A.

## Rollout and rollback

1. **The final PR into `develop`,** after AURO-146's.
2. **DAE.**
   - DAE loaded the seed once (step 10), so its log keeps the old rows. It keeps its current pack too, because the new PDF's figures wouldn't match its `/decisions`.
   - When Thahsan next has DAE's database rebuilt, copy the new PDF into its `evidence-packs` volume first, as step 11 does, and check the printed SHA-256 against the seed's.
   - DAE's realm was imported once, so its running Keycloak doesn't get the three users. Nobody signs in as them, and a rebuilt DAE imports them.
3. **UAT.** Before the release's reset, copy the new PDF into the volume, as step 13 does, and check the SHA-256.
4. **Rollback.** Deploy the earlier build and reset. The earlier pack is still in the volume under its own name. DAE changes only with a rebuild, so it rolls back the same way.

## Observability

The seed logs nothing. After a reset, three checks show within the hour whether something is wrong:
- `/decisions` shows Wednesday's Model E row, blocked by `pii-stays-in-canada`.
- Copilot's rows act for six different people.
- `/evidence` downloads the pack. A missing or changed file answers 500, and the registry logs `evidence.file_failed` with the pack ID.

## Risks

- **The PDF isn't copied before a reset,** and the evidence beat answers 500. Rollout steps 2 and 3, and task 4.2, copy it first and check its hash.
- **AURO-146 slips, or lands with other names.** The build waits for it, and task 0.2 reconciles the ids, names and figures with what it merged.
- **Someone later puts a new person in `finance-leads`.** They'd get Teams cards with no Entra account on UAT. The "new staff approve nothing" unit test fails first.

## Stop and amend

- A locked suite fails because of a row this changes.
- AURO-146 lands with `pii-stays-in-canada` somewhere other than `approved-models`.

## I'm not sure about

Answered by Thahsan on #590, 10 Dec:
- **Seed merge order.** AURO-212's `-Seed` (#579) changes `seed.sql` too. Should AURO-185 wait for it?
  - No. #579 adds Claude's principal and resources but no decision, and doesn't touch the pack, so only this change rebuilds the PDF.
  - Whichever lands second merges the seed's principal block, `ruleset_test.go`'s lists and WALKTHROUGH step 16.
- **The new staff's realm users.** With no role, the three sign in to nothing they can use, only the console's no-role screen. Are their realm users worth adding?
  - Keep them. They give each new identity a real subject, and the "same people" test holds the seed and the realms together.
- **No Entra on UAT.** On UAT the new staff are only names in the rows, with no demo-tenant account. Is that enough for the demo?
  - Yes. In the demo nobody signs in as them.
- **Copilot resources.** Monday's read is of the applicant files, which sit in the case system rather than Microsoft 365. Should it move too?
  - No. `config/connect/connect.example.toml` maps the `NorthwindApplicantFiles` SharePoint site to `applicant-files`, so a Copilot read there is what Connect would record. It's also the one read whose resource declares `{pii}` itself.
