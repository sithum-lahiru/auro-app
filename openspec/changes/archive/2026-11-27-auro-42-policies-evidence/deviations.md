# Deviations: AURO-42

## Sub PR 1a (the tiles)

- **Low. The Policies header has the mockup's subtitle,** "Named sets of rules, applied to people, apps, agents or models. Use Auro defaults, copy them, or write your own." The plan gives Evidence its subtitle but doesn't mention one for Policies. It's copy, with no data behind it.

## Sub PR 2 (the detail)

- **Low. `DetailPanel`'s `title` takes a `ReactNode`, not only a string,** so the panel's heading can carry the status chip beside the name, as the "a retired policy through a link" scenario asks. The heading is still keyed by `itemKey`, so focus works as before, and `/decisions` passes a string, unchanged.
- **Low. The table's rows are keyed by the policy's key, not its id,** because the key is what `?policy=` carries and `onRowAction` hands back the row's key. Keys are unique in the registry.

## Sub PR 3 (Evidence, and Piyal's housekeeping on #463)

- **Low. While the detail loads, the panel's heading reads the policy's key,** not a generic "Policy", so a screen reader hears which policy when focus lands on it, and the not-found state names it (Piyal on #463). The key is already in the URL.
- **Low. A policy with no rules reads "No rules"** instead of a Rules heading over an empty list (Piyal on #463). The spec says nothing about an empty rule list.

## Found by the final fidelity check

- **Low. The panel shows a Version row,** with the same label as the table's version cell (decision 9). The requirement lists status, maps to, source, applied from and rules; the version is one more read-only field from the same response.
- **Low. The role-guard denied state has a line under its title,** "Your role doesn't include it. Ask an administrator if you need it." The spec names only the title. It's copy, as the other screens' denied states have.
