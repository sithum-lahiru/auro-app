# Design: AURO-124 walk Connect on the demo tenant

No interface or data change. The walk runs on a laptop's local stack against the demo tenant, as `python/connect/README.md` describes.

## The walk

As Maya, with prompts made fresh on the day. It's AURO-76's walkthrough, with step 2's file changed.

| Step | Where | File | Expected row |
|---|---|---|---|
| 1 | Copilot Chat | The applicant file on its site, labelled Personal Information | From the audit only, `unmatched`, on `applicant-files`, flagged by `no-pii-reads-by-vendor-agents` |
| 2 | Copilot Chat | A labelled file that's only in Maya's OneDrive | The same, on `northwind-onedrive` |
| 3 | Copilot Chat | The unlabelled policy file on its site | From the audit only, `unmatched`, on `policy-library`, allowed |
| 4 | Word, at least 5 minutes after step 3 | The labelled copy of the applicant file in Maya's OneDrive, open | Provisional from the export, flagged by the same rule, then confirmed by the audit with a superseding decision |

**If the audit is read before the export,** step 4's row arrives `unmatched`, with no provisional row. That's timing, not a failure: the export runs every 5 minutes and the audit every 15, and on 14 Dec the audit had Word's records in about 2 minutes. Record it, then repeat step 4 just after an audit run, at least 5 minutes after any Chat prompt, so the export is read first.

**The label stays on a tenant that UAT and the demos share,** so it's made to reach nobody else:

| Part | Setting |
|---|---|
| Label | Personal Information, for files and emails, with no encryption and no content marking. Connect holds back a file that Graph won't read, and the rehearsal never tried an encrypted one |
| Policy | Published to Maya only, with no default label, no mandatory labelling and no justification prompt |

Record for each: when it was asked, when each row arrived, and the match method. Also record whether the Word row's export and audit items merged into one, and whether the export listed Word's open document.

## Test strategy

No locked tests, as no behaviour changes. The walk is the test, and it passes when all four rows arrive as above, with step 4 repeated if the audit was read first.

## Non-functional requirements

- **Security:** the certificate's key, the ref key and Connect's token stay outside the repo. The demo tenant gets its own certificate and ref key, never the test tenant's. If the test tenant's certificate is on Auro Connect, it goes as soon as the new one works (task 1.5).
- **Privacy:** fictional files only. No tenant, object, client or label ID goes in the repo, a command line, output or Plane. Results are counts, times, resource keys and reasons. The audit holds everyone's Copilot activity on the tenant, not only Maya's, and the first run reads 7 days back, so other people's metadata reaches the laptop's database. Once the results are recorded, Connect stops and `make db-reset` clears it (task 3.2).
- **Performance, accessibility:** N/A.

## Rollout and rollback

Nothing deploys. To undo it, stop Connect and run `make db-reset`. The label, sites and files stay on the tenant for later demos. Certificates don't: a key can read Copilot activity and files across the tenant, so once the results are accepted Piyal removes every certificate on Auro Connect and deletes its key (task 3.4).

## Observability

Connect's `connect.run` lines should end `ok`, and the README's log filter lists any that don't. `unresolved` counts a whole run, so an earlier prompt on a deleted file can raise it. Look into any count, but it doesn't fail the walk.

## Risks

- **Earlier activity appears too.** Connect's first run reads 7 days back, so AURO-295's and AURO-297's prompts can add rows, and `make db-reset` seeds illustrative Copilot rows. Tell the walk's rows apart by time.
- **The spikes' clean-up removes something the walk needs,** such as `Audit.General`. That part of the clean-up waits until the results are recorded.
- **A new label can take up to a day to reach Word and OneDrive,** so it's made first, and the labelled files wait for it.

## Stop and amend, specific to this plan

- The label needs a setting other than the ones above, or has to reach anyone but Maya.
- A row is missing or wrong because of Connect's code or the rules.

## I'm not sure about

1. **Chat with two copies of a file.** In the rehearsal, Chat listed both copies of the applicant file, so OneDrive got no row of its own. Proposed: step 2 uses a file that's only in OneDrive, which did get its own row on 16 Nov.
2. **The audit's delay.** It was about 2 minutes on 14 Dec, about 100 minutes on 14 Nov, and Microsoft says up to 12 hours for first content. Proposed: leave Connect running, and don't call a row missing until 12 hours have passed.
3. **Rule 3 misfiring.** A Chat record could take the Word row by person and time. The rehearsal didn't see it and couldn't rule it out. Proposed: keep the 5-minute gap, and record it if any row is `user_time`.
4. **AURO-212's timing.** It reworks Connect's source loop and config. Proposed: walk `develop` as it is on the day and record the commit, without waiting for AURO-212.
