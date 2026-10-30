# ADR-009: Keep Vendor Specifics in Adapters

## Status

Accepted

## Date

2026-10-30

## Context

The demo and first client use Microsoft, but Auro must also govern other vendors' AI. Convenience on the demo could easily build Microsoft into the core.

## Decision

Auro is one kernel, shipped as the same images to every client. It has exactly two extension points: policy packs and connectors. There is no plugin system.

- **Every way in looks the same.** A vendor hook, the gateway and a compliance API adapter all produce the same decision request and the same log entry.
- **Rules never name a vendor.** They use data classes and actions. Adapters map vendor fields, such as a Purview label ID, onto those.
- **Only adapters know a vendor's API.** Core packages import no vendor SDK.
- **Hooks are thin translators.** A hook endpoint authenticates the vendor, maps the payload, calls the Authorizer over gRPC and returns the vendor's reply format. It holds no copy of the rules.
- **Each way in declares its limits:** what happens when Auro is slow, whether it can wait for an approval, and whether a check is read by API or attested by a person.

### Closed vocabulary

| Concept | Values |
|---|---|
| Principal types | `person`, `app`, `agent`, `vendor_agent` |
| Resource types | `model`, `data_source`, `tool`, `system` |
| Actions | `invoke`, `read`, `write`, `call`, `export` |
| Data classes | `phi`, `pii`, `pci`, `internal`, `public` |
| Conditions | `purpose`, `data_class`, `time`, `residency`, `coverage`, `approval` |
| Decisions | `allow`, `deny`, `pending` |

`coverage` is a law-neutral condition meaning a resource meets a named contractual requirement.

## Overrides

- Architecture section 7: `baa_covered` is replaced by the `coverage` condition.

## Rationale

The next vendor should cost one adapter, not a redesign. Claude has live hooks and a compliance API, and ChatGPT has a compliance API, so both fit these same two shapes. A closed vocabulary keeps policies portable and stops one client's needs reshaping the kernel. A single Authorizer keeps "one decision engine" true.

## Consequences

- Adding a vendor means adding an adapter, with no kernel change.
- Vendor gaps stay explicit, because each way in states what it can't do.
- Some vendor detail is lost in mapping, so adapters keep their join keys in the decision record.
- Reviewers must reject vendor names in core code, or the rule erodes.

## Alternatives Considered

- A plugin system: rejected, because two extension points cover the known needs.
- Rules that reference vendor fields directly: rejected, because policies would stop being portable.
