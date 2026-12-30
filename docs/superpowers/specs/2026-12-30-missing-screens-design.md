# The console's missing screens

Sithum approved this on 30 Dec 2026 ("Build all four"). The source is the "Auro prototype v2" file.

## What and why

Overview, Audit Trail and Evidence were skeletons, and Policies had no way to write a policy. These screens fill the gap, so the whole console can be shown and clicked through.

| Screen | What it has |
|---|---|
| Overview | Waiting for you, a sunrise with a button for each kind of thing to review and its count, which is there only when something waits. The sun is the requests and each ring an agent, and a button lights its part. Below it, four cards that open what they count, each with its number at the top and, in the bottom corner, a chevron that moves under the mouse, then recent decisions at full width, then active policies and latest policy changes, always side by side. Each row in them is a link to the policy or its audit log, with the same chevron |
| Audit Trail | A tab for each result, counts in the table's own tabs, the action first, with an icon for what it was done to, then its result, entry point, policy, time and who, search, entry point, time range, a record's panel with a copy button beside its ID, people's changes, CSV and Excel export |
| Evidence | The packs, creating one, its report in 8 sections, its files with previews, and a real ZIP |
| Policies | The builder (library, own, file), On, Record only and Off, change, copy, export, and each policy's audit log |
| Inventory | Who used an item, over 7, 14 or 30 days, and its review log, each in a tab |

## Decisions

- **Look:** the First Light design as it stands. The prototype gives layout and wording, not styling.
- **Data:** Northwind Housing Agency, not the prototype's Halden Mutual.
- **Demo only where the API falls short:** `isDemo()` decides. The demo reads `shared/services/demo`, which is in memory like Access Control's data, and starts again on a reload. In the product, Overview, Audit Trail and Evidence keep today's stand-ins until they're wired to the API, and Policies keeps its page over the API. So nothing there says it saved when it didn't.
- **One set of records:** every page counts from the same list, so their numbers agree. A change made on one page shows in Audit Trail.
- **Files:** the ZIP, Excel, PDF and JSON files are made in the browser with no new dependency.
- **Metadata only (ADR-022):** no record holds a prompt, an answer or a file's contents.

## Approaches

1. **Build all of it, with made-up data where the API falls short.** Picked. It matches how Access Control and the library's Add already work.
2. **Only what the API has.** Smaller, but with no builder, pack creation or report.

## Left out

The Teams messages page, the "MVP scope" page and the prototype's top bar. They explain the prototype.

## Before it merges

It needs a Plane ticket, an approved plan, a delta to `openspec/specs/console`, and splitting into PRs under 600 lines.
