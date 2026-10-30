# ADR-000: Record Architecture Decisions

## Status

Accepted

## Date

2026-10-30

## Context

Auro starts from a received team pack (29 Oct 2026) that lists its own decisions, pack ADRs 01 to 21. Some of its defaults have already changed, and we have made decisions it doesn't cover. Without one record, the pack, our notes and the code will drift apart.

## Decision

We will record significant architectural decisions as ADRs in `docs/adrs/`.

- Files are named `adr-NNN-kebab-case-title.md`, with the heading `# ADR-NNN: Title`.
- Sections, in order: Status, Date, Context (optional), Decision, Overrides (when needed), Rationale, Consequences, Alternatives Considered (optional).
- Status is Accepted, Superseded or Deprecated. Proposed and rejected decisions live in branches and pull requests.
- A number is taken when its pull request opens. Numbers are never reused or changed.
- ADRs stay short.

### The received pack

- Pack documents are never edited.
- Our numbers are our own. A reference to the pack's numbering is always written as "pack ADR 08".
- An ADR that changes the pack has an Overrides section naming the section or ticket it changes.
- `docs/adrs/README.md` maps every pack decision to the ADR that answers it.

## Rationale

ADRs explain why a choice was made, which helps new team members and gives coding agents context. The pack's numbers describe its own plan, including superseded entries and decisions due in January. Reusing them would tie our record to that sequence just to keep citations matching.

## Consequences

- There is one place to find what was decided and what changed from the pack.
- The pack stays as received, so it can be compared with what we did.
- Readers need the index to get from a pack number to our ADR.
- ADRs need ongoing care to stay current.

## Alternatives Considered

- Reusing pack numbers 01 to 21 for our ADRs: rejected, for the reason above.
