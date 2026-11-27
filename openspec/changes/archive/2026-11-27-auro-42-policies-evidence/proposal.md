Tier: T1

# AURO-42: the Policies screen, and Evidence as the mockup

Plane: AURO-42, "U-005 · Policies and evidence screens", planned under AURO-182 and built under AURO-183. Author: Sabesan (`sabesan`), taken over from Kasun on 26 Nov. Due on `develop` by Fri 27 Nov. The contract is settled in AURO-161 (Thahsan's comment on AURO-42, 24 Nov), and AURO-162 serves it with real data.

## Problem

The CEO's feedback on 24 Nov asks for a Policies screen in Demo 1, and for the console to match the mockup, `Auro_UI_Mockups.html` (attached to AURO-38 on Plane, not in the repo). Today Policies is a disabled item in the sidebar. Someone who wants to see which policies govern Northwind's AI, and which rules they hold, can't. The Evidence screen exists, but its columns and header don't match the mockup's screen 07.

Tier T1, as the ticket sets it: console only, reading operations AURO-161 defined and AURO-162 serves. No contract, schema or request-path change. It isn't T0, because it changes the console spec's sidebar and evidence scenarios.

## What changes

- **`/policies`**, for admin and auditor, read only, as the mockup's screen 04:
  - Three tiles from the summary's `policies` block: active (Auro defaults and custom), rules in use (and how many are shared, when any are), and not applied.
  - A table from `/policies?status=active&status=not_applied`: the name with its version and base version, the source, the rule count and the status.
  - A detail panel from `/policies/{key}`, opened by a row, with `?policy=<key>` in the URL: what it maps to, its source, the commit it was applied from, and its rules in order, each with its sentence, its effect and "Shared · n" when more than one active policy holds it.
  - Browse Auro library, New policy, Copy as custom, Compare and Open in Git, shown disabled.
- **`/evidence`**, as the mockup's screen 07: a subtitle, a disabled Generate, and the columns Pack, Period, Status and Download. Created goes.
- **The sidebar's Policies item becomes a link.**

## Non-goals

- The mockup's "Applies to", "Approved by", "Feeds", local changes ("Changed"), drafts and its draft tile, none of which the API has.
- The Evidence mockup's Pages column, and "What the privacy pack contains" (Sabesan, 26 Nov: left out).
- Generating a pack (V-003), copying, comparing or editing a policy. "Open in Git" stays disabled: `lastApply.repo` is a name, not a URL.
- The Rules screen (mockup 04b), which is AURO-165.

## Blast radius

- **Console:** new `features/policies/`, `routes/policies.tsx`, `features/evidence/` (header and columns), `features/session/constants/screens.ts` (one `href`), `policyOriginLabels` in `features/policies/constants/`, and Playwright's `direct-loads.spec.ts` and `smoke.spec.ts`.
- **Spec:** `console`: the demo screens, the sidebar, unbuilt screens and evidence packs, modified from `develop`'s wording, as this lands before AURO-39 (Kishon, 27 Nov); two requirements added.
- **No Go, SQL, contract, migration, job or flag.**
