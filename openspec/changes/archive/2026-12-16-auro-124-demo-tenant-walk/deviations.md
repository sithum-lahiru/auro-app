# Deviations: AURO-124 walk Connect on the demo tenant

## Differences from the plan

- **Low.** The walk ran on 16 Dec, the same day as most of the prep, where `tasks.md` says the prep comes at least a day before. The label had already reached Maya, and Chat found all three files at the first try.
- **Low.** Maya was given read access to `NorthwindPolicyLibrary`, which the plan didn't mention. Step 3 needs it, since Copilot only reads what Maya can open.

The rest of this file is the record of the prep, the setup and the walk.

## Prep record

**1.1, the label, 15 Dec.** Made in Purview as `design.md` sets out:

| | As made |
|---|---|
| Label | Personal Information, for files and emails. No encryption, content marking or auto-labelling |
| Policy | "Personal Information for Maya", published to Maya only. No default label, mandatory labelling or justification prompt |
| Label inheritance | Off for email attachments and for meetings. Purview ticks "Inherit label from files shared to meetings" by default, so it was unticked |

- The "Turn on now" banner for SharePoint and OneDrive didn't show. That doesn't prove the setting is on, so Maya applying the label in Word on the web was the check, and it passed on both SharePoint and OneDrive.
- It had reached Maya by 08:05 on 16 Dec, about 8 hours after it was published.
- Thahsan took Piyal out of Information Protection Admins on 16 Dec, which left the group empty.

**1.3, the policy library, 16 Dec.** `NorthwindPolicyLibrary` is a communication site, so it made no Microsoft 365 group or mailbox. It holds one fictional file, `NW Remote Work Policy.docx`, made in Word on the web with no label applied.
Maya is a site visitor with read access, which the plan didn't mention and step 3 needs. Maya opened the file in Word on the web.

**1.2, the applicant files, 16 Dec.** `NorthwindApplicantFiles` is a communication site too. It holds one fictional file, `NW-2026-0042 Applicant intake.docx`, and Maya is a site member with edit access. Maya labelled it Personal Information, and the label was still there after a reload.

**1.4, Maya's OneDrive, 16 Dec.** It holds `NW-2026-0042 Applicant copy.docx`, a copy of the applicant file, and `NW-2026-0057 Home visit notes.docx`, which is nowhere else. Both are labelled, checked after a reload.

- SharePoint's Copy to, used about 2 minutes after the applicant file was labelled, made a copy with no label. Maya labelled the copy by hand. Check a copy's label before relying on it.
- Word showed an automatic Copilot summary when Maya opened the applicant file. It may leave Copilot records of its own, so tell the walk's rows apart by time.

**1.5, Connect's certificate, 16 Dec.**

- Auro Connect held one certificate, and no client secret or federated credential. It starts on 10 Nov 2026, the day the test tenant's was made and a week before this app was, so it's taken to be the test tenant's. It needed replacing.
- Its five application permissions match `deploy/entra/README.md`, all with admin consent, and it has no others.
- The demo tenant's own certificate was made and added the same day. It lasts 30 days, and its key is outside the repo.
- Connect's own credential code signed in with the new certificate on 16 Dec. The tokens for Microsoft Graph and the Office 365 Management APIs carried the five permissions. The old certificate was then removed from Auro Connect the same day, so only the new one remains.

**1.7, the local config, 16 Dec.** The ref key, Connect's token and its config are outside the repo. The config maps the two sites, then every other SharePoint site and every OneDrive.

**1.6, the audit, 16 Dec.** `Audit.General` is enabled. It delivered 8 batches in the last 2 days, the newest within minutes of the check, and none the day before that. Purview showed no prompt to start recording.

## Setup record

**2.1, the local database, 16 Dec.** The three seed values were looked up with Connect's own app and written to `.env` without being shown. They replaced three older ones. After `make db-reset`, Maya had a Microsoft identity, and the Personal Information label was mapped to `pii` for the same tenant.

**2.2, the services, 16 Dec.** The registry, the Authorizer and Connect run from the code on `develop` at `a5e28d2b`. This branch adds only this plan to it. Connect's first runs all ended `ok`:

| Source | Read | Sent | Unmapped | Unresolved |
|---|---|---|---|---|
| Labels | 1 | 1 | 0 | 0 |
| Export | 37 | 1 | 9 | 4 |
| Audit | 29 | 1 | 7 | 2 |

- The one interaction sent is Maya's, at 02:38 UTC on `applicant-files`. The export gave a provisional row, flagged by `no-pii-reads-by-vendor-agents`, and the audit confirmed it by its ids with a superseding decision.
- Piyal, who was signed in as Maya, didn't type that prompt. It's most likely Word's automatic summary, which showed when Maya opened the applicant file at about that time. So in the walk, opening a labelled file in Word can add a flagged row of its own.
- The export's 4 unresolved are Word prompts from 14 Dec, each on a OneDrive file that Graph answers 403 for. Graph gives the same 403 for a file name that doesn't exist, so they're most likely files deleted or renamed since, as AURO-76 found. The audit's 2 weren't looked at one by one.
- Connect's own lookup found all four of the walk's files, by a direct link and by a `Doc.aspx` link. It read the label on the three labelled files, and none on the policy file.

## Walk results

**2.3 and 2.4, 16 Dec, all four steps passed.** Run as Maya, on the code at `a5e28d2b`. Times are UTC.

| Step | Asked | Row arrived | Match | Resource | Decision |
|---|---|---|---|---|---|
| 1. Chat, the applicant file on its site | 03:07:14 | 03:12:45, audit | `none`, `unmatched` | `applicant-files` | Flagged by `no-pii-reads-by-vendor-agents` |
| 2. Chat, the file only in OneDrive | 03:07:50 | 03:12:45, audit | `none`, `unmatched` | `northwind-onedrive` | Flagged by the same rule |
| 3. Chat, the unlabelled policy file | 03:08:24 | 03:12:45, audit | `none`, `unmatched` | `policy-library` | Allowed by `vendor-agents-read-for-a-person` |
| 4. Word, the labelled copy in OneDrive | 03:18:29 | 03:23:13, export; confirmed 03:27:51, audit | `ids`, `confirmed` | `northwind-onedrive` | Flagged by `no-pii-reads-by-vendor-agents`, then a superseding decision, the same |

- **Step 4 didn't need repeating.** It was sent just after an audit read and 10 minutes after the last Chat prompt, so the export read it first. No row matched by `user_time`.
- **The export listed Word's open document,** since the provisional row already had its resource and label. The confirmed row holds one item.
- **The walk ran on the day of the prep,** not a day later. Chat found all three files at the first try, and the applicant file had last been changed about 30 minutes before.
- **No run held a prompt back as unresolved** after the first ones, and every run ended `ok`.
- **Opening the copy in Word added no row of its own** by the 03:27 audit read, unlike the morning's automatic summary.
- With two accounts signed in to one browser, Copilot in Word asked for a sign-in before step 4.

**3.3, the docs, 16 Dec.** `python/connect/README.md` didn't change, since the walk found nothing in it to fix.

**3.2, the laptop's data, 16 Dec.** The services are stopped, and `make db-reset` cleared the walk's rows. The database holds only the seed again, with no Connect runs, sources or labels.

**3.4, the certificate, 16 Dec.** Thahsan accepted the results. The walk's certificate was then removed from Auro Connect in the demo tenant, and none is left there, nor any client secret or federated credential. Its key was deleted from the laptop, so Connect can't sign in to the demo tenant until someone adds a new certificate.

AURO-331 follows up the flagged row that Word's automatic summary most likely added (2.2).
