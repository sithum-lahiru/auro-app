# Tasks: AURO-124 walk Connect on the demo tenant

## 1. Prep, at least a day before the walk, or two while the label reaches Maya

- [x] 1.1 Make the label, since the tenant had none on 15 Dec:
  - In Purview's Information Protection overview, or on its Sensitivity labels page, look for the "Turn on now" banner for sensitivity labels in SharePoint and OneDrive. If it's there, Thahsan turns it on first, since it needs a Global Administrator: until then, Office for the web can't apply a label, and SharePoint doesn't read one from an uploaded file
  - Create and publish Personal Information with the settings in `design.md`, and record them in `deviations.md`
  - Once it's published, tell Thahsan, who takes Piyal out of Information Protection Admins
  - Wait until Maya can see it, which can take a day, before 1.2 and 1.4
- [x] 1.2 Make the `NorthwindApplicantFiles` site with the fictional applicant file, labelled Personal Information. Give Maya edit access and label it as Maya, the only person the policy reaches
- [x] 1.3 Make the `NorthwindPolicyLibrary` site with the unlabelled fictional policy file
- [x] 1.4 Put two labelled fictional files in Maya's OneDrive: a copy of the applicant file, and one that's nowhere else
- [x] 1.5 Confirm that Connect's certificate is on Auro Connect in the demo tenant, its private key is at hand, and its permissions have admin consent. If it's the test tenant's certificate, which is likely, or its key isn't at hand, make a new one, and remove the old one from Auro Connect as soon as the new one works
- [x] 1.6 Confirm that audit recording is on and `Audit.General` is started
- [x] 1.7 Outside the repo: a ref key and a Connect config for the demo tenant, with its site URLs

## 2. The walk

- [x] 2.1 Set the three `AURO_SEED_MICROSOFT_*` values in `.env`, and run `make db-reset`
- [x] 2.2 Run the registry, the Authorizer and Connect from `develop`, and record the commit
- [x] 2.3 Run `design.md`'s four steps as Maya
- [x] 2.4 Wait for the audit, and check each row against the table. Repeat step 4 if the audit was read before the export

## 3. Record and close

- [x] 3.1 Results in `deviations.md` and on AURO-124, with the label's settings and no IDs
- [x] 3.2 Once 3.1 is done, stop Connect and run `make db-reset`, so nobody's Copilot activity stays in the laptop's database
- [x] 3.3 `docs/data-model.md`'s open point, `deploy/entra/README.md`, and any fix to `python/connect/README.md`
- [x] 3.4 Once the results are accepted: remove every certificate on Auro Connect and delete its key, unless someone named on AURO-124 needs one kept, with a removal date
- [x] 3.5 `/self-review`, then the final PR into `develop`, archiving the change
