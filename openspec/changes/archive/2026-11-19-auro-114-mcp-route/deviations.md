# Deviations: AURO-114 the MCP route through agentgateway

## Group 1: four additions beyond the tasks' text (Low)

#305's review asked for these to be logged. None changes the route's config.

- **`config/CLAUDE.md`, new.** `docs/REVIEWING.md` wants a new trap in a `CLAUDE.md` or an ADR: v1.7.0 expands `${...}` in YAML comments too, and won't start on one it can't resolve. The file also says the two gateway files change together.
- **The MCP address in `deploy/compose/README.md`'s services table.** Task 1.3 names only its section.
- **The approve-and-retry block in that section.** Task 1.3 asks what each call returns before and after approvals. The block also has a Finance lead approve in the console's inbox, then retries with the approval's ID, allowed once, as task 3.3's walkthrough ran it.
- **Two more steps in `docs/DEPLOYMENT.md`'s "The MCP route on DAE".** Task 1.4 names only the check from `connect`. Step 2 checks DAE's database has AURO-107's three tools first, because DAE's seed can't run twice and the list is empty without them (#305's S1). If they're missing, its fallback rebuilds DAE's `auro` database, which drops every decision and approval written since the seed, so it needs Thahsan's go-ahead. That's the rebuild "Adding the Authorizer to the running DAE" already used, written into the step because that section is due to be deleted (#373's review). Step 4 adds 4002 to "Adding the gateway"'s network check, for TM-AZ-1.

## Not built: the argument fingerprint (Low)

AURO-28 asked AURO-25, or AURO-114 if that was simpler, to record a keyed fingerprint of a tool call's arguments on a held call and on its retry (ADR-032). Neither plan took it, so the MCP route records none, and evidence can't show whether an approved retry carried the same arguments. #373's review found it (F1). It's AURO-149, after the demo, with AURO-130's enforcement, and ADR-032's consequences now say so.
