# Access Control page, on Astryx

A trial on a local branch. It has no Plane ticket or approved plan yet, so it can't merge as it is.

## Why

The clickable prototype puts everything about what an agent may use in one place. This builds that page in the real console, so the team can judge both the page and Astryx on working code.

## What it does

- `/access`, "Access Control" in the sidebar's Platform group, for all three roles.
- **Permissions**: agents and MCP servers that are not reviewed, approved or blocked. Search, filter by kind, approve or reject several at once.
- **Approvals**: requests waiting, approved, denied and expired.
- **Side panel**: details, a server's connection, tools and history, with approve, reject, block, unblock, change tools, change owner, add a server and edit its connection.
- Admins and approvers can change things. Auditors read only. Only a person a request was sent to can decide it.

## What it doesn't do

- **It enforces nothing.** The data is made up and lives in the browser tab. A reload resets it, and the page says so.
- It doesn't change `/agents`, `/approvals`, the Go API or any contract.

## Policies

`/policies` has the same structure, on the real API: tabs under the title, then a card with a search and a table, and a side panel for the open policy.

- **Your Policies**: every policy, the ones that are on first, filtered by source. On or Off is a column rather than tabs. Off is an Auro policy the client hasn't applied (`not_applied`).
- **Auro Library**: Auro's own policies, as cards with a search. Each is a white card on a grey one, with an icon, its name and its first rule's sentence. Its rule count, Details, and Add or Added are along the grey edge. The list only counts rules, so each card asks for its own policy. **Add works only in the demo**, for an admin: it asks the demo's own server, not the API, and the demo forgets it when it restarts (the hosted one, on a reload). The product shows it off, since a card there must not say a policy is on when it isn't. Adding one for real is a contract change.
- The prototype's **Record only** status is left out, because the API has no such status. Adding it is a contract change.
- New Policy is shown but can't be used, because policies are written in Git.
- The three number tiles are gone. The page loads every policy, so its search and counts cover them all.
- What the two pages share is in `shared/components/astryx/`.

## Approaches

| Approach | Trade-off |
|---|---|
| **Astryx, contained to this page, and later Policies (chosen)** | Shows the design as asked. Conflicts with ADR-016 |
| The console's own primitives | No conflict and easier to merge, but not Astryx's look |

## How

- `services/access-rules.ts` holds the rules as one pure function, `applyChange(state, change, actor, now)`. `services/access-service.ts` wraps it in an async, in-memory store. Real endpoints would replace the service, and the hooks and screens would stay.
- Astryx's CSS loads only with the pages that use it. Its theme takes the console's own tokens, so colours and fonts match. `tokens.css` fixes the cascade layer order, and restates `--color-accent`, the one token name both systems use.
- The page, filters and open item are in the URL (ADR-017).

- Astryx names two tokens `--color-success` and `--color-warning`, which `tokens.test.ts` bans from the build. That check now reads only the console's own stylesheet.
- The sidebar follows the prototype: six items, and a count on Access Control. The count is the real number of approvals waiting, from the summary. It doesn't include this page's demo data, so approving or denying here doesn't change it. An approver sees no count, because the API refuses them the summary.
- `/approvals`, `/rules` and `/microsoft` left the sidebar but still open by address. The console spec (`openspec/specs/console`) still describes the old sidebar.
- **The look is the Auro Design System**, as `2026-12-30-first-light-design.md` sets out: its colours, fonts, shapes and logo. The small type scale is the console's own.
- **The layout follows a reference screenshot**: the screen sits on a rounded white panel with no border (16px corners, where cards have 12px), the sidebar is a plain list on the paper behind it with white only under the open item, and each list on this page is a white card. Status is a row of folder tabs along the card's top, each with a circle in its status's colour and its count: the open one is white with a curved top and a soft shadow, and joins the card, the others are on a paper strip, with no lines between them. The open tab's circle is filled, and the others are dotted outlines.
- For now the work is on Overview, Access Control, Policies and Inventory. Audit Trail and Evidence open from the sidebar on their titles and a skeleton table, and Overview on its title and skeleton tiles and cards, as stand-ins until they're restyled. Their real screens are still in the code. When Overview's returns, it leaves out the banner for the oldest pending approval.
- `yarn demo` in `console/` runs those four pages on made-up data, without Go, Docker or a sign-in. Access Control's own data is separate, but both start with two approvals waiting.
- Inventory (`/agents`) has Access Control's layout, and replaces the grouped registry that read `/api/v1/agents`. Its tabs are Agents, MCP Servers and Workflows. It's read-only: a row opens its details, and changes happen on Access Control. It shows Access Control's own made-up records, so both pages agree, because the API has no review dates, use or model yet. Those records and the small parts both pages draw live in `console/src/shared/`. A review is due six months after the last one, and counts as due soon in its last 30 days. Export saves the listed rows as CSV or Markdown, in the browser. The prototype's line under the title and its "nobody has reviewed them" banner are left out.
- In Access Control's and Inventory's tables a person is a small profile picture, and the name shows on hover (`PersonPicture`). Who gave access is a name, in the line under its date. The API sends no pictures, so the made-up people have AI-generated ones from uifaces.co, kept in `console/src/shared/assets/people/`. That site's free licence covers mockups and prototypes, not live, public apps. A name with no picture, such as a company's, shows as words. An owner who has left has an exclamation mark on the picture, and the hover text says so. The side panels show names, and that warning, in words.
- `yarn demo:build` builds the same demo as plain files in `console/dist/demo`, with the data inside and no server, to host for someone to look at. The product's build doesn't include it. `netlify.toml` has Netlify build and publish that one.
- Icons are from the free part of Streamline's Core Solid set, in the text's colour. Astryx's plain controls, such as chevrons and the close cross, keep Astryx's icons. The credit is in `third_party/streamline-core/README.md`.
- Behind the sidebar and around the screen is paper (`--color-ground`) with slight copper and rose glows (`--background-image-glow`).
- Every page fills the content panel, with 48px of padding at the sides (32px in windows under 1280px) and 32px above and below, from `SessionFrame`. No page sets a width of its own.
- Feature names have a capital on each word, as in Audit Trail. Other headings, such as Recent decisions, don't.
- No page has a line of description under its title. Access Control no longer has a notice that its data is made up, though it still is.
- Every page leaves 32px between its sections, and 20px between cards side by side.
- Buttons, tabs and inputs on Access Control are as tall as the console's own buttons: 40px, or 32px where small.
- The console is light only, whatever the device is set to. Its dark values are gone, so `openspec/specs/console-design-system`, which still describes a dark mode, is out of date.
- A button beside the logo collapses the sidebar to a 60px strip of icons, and the screen takes the width. Collapsed, the button fades in over the logo while the mouse or the keyboard is in the strip. The names show as tooltips, and the browser remembers the choice (`auro.side-menu` in `localStorage`).
- Text boxes, dropdowns and checkboxes have a soft outline (`--color-field-line`). Outlined buttons keep the stronger one.
- Adding starts by asking what to add. An MCP server is the only choice for now, and its form follows once it's chosen.
- A tool can touch several kinds of data. They're ticked in a list under the tool, which scrolls past five. A policy rule on any one of them applies to the tool.
- The side panel has two widths: 440px for adding or editing an MCP server, and 620px for everything else. It has 24px of padding at the sides, and above and below its content. Tabs that come first sit 4px under the header, and the line under them runs from edge to edge. The status is a badge at the right end of the header, before the close button. In a list of details the labels are regular and grey, and the values are medium and in the main text colour. Its rows are 24px apart, or 16px where the labels are beside the values. Its buttons sit at the right end of the footer, with Back to the left of the main one. When a change is refused, the reason is a full-width banner that stays just above them. It has a short title, and a line saying what to do about it. When connecting to a server fails, its Connect button also turns red and says Failed for 3 seconds, and can't be pressed until it changes back. When it works, a full-width green banner under the header says how many tools were found. Blocking or rejecting has an amber one there, saying what stops, and a Cancel button that goes back to what was open. Other notes are banners there too: who blocked an item, that a vendor agent keeps working in its own platform, and that a request was sent to someone else. Approve has a tick, and Reject and Deny are red with a cross. An audit log has 12px icons and no lines between its entries. Every side panel slides in and out over 0.4 seconds, and a click outside closes it, forms included.
- Buttons are flat, with 8px corners.
- A row waiting for review has two icon buttons, a green tick to approve and a red cross to reject, each flat and with a tooltip.
- Every data table takes up at least 400px, on every page. Its rows keep their own height, with the space left under them. The lines between rows run from edge to edge, and the one under the header is 2px. Header text is `--color-ink-subtle`, 4.6:1 on white.
- The waiting count is copper on pale copper, because a person is needed. The status tabs' counts have nothing behind them. The person's initials are teal on a clear glass circle.
- The sidebar's footer is the person's initials and name, which open a menu: Settings, Account and Log out. Settings and Account have no pages yet, so they can't be chosen. The person's role and the organisation's name no longer show.
- Where a list and its detail panel don't fit side by side, the panel goes under the list.

## To settle before merging

1. ADR-016 allows only Tailwind and our own primitives. Astryx needs that decision changed.
2. Per-agent tool switches don't exist in the backend, where policy rules decide tool access. Someone has to decide how the two fit together.
3. The API refuses approvers the agent list today, but this page shows it to them, as the prototype does.
4. How people reach the real approvals inbox, now that the sidebar links to the demo page.
5. The new look. ADR-016 and `openspec/specs/console-design-system` still name the Type B tokens, their colours and Funnel Sans.
6. A Plane ticket, an approved plan that names the new dependencies, and smaller PRs.
