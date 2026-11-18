// The Privacy Act starter: Auro's default rules for agents and vendor agents.
// Each policy is one registry.rule, its whole text the rule's condition. A
// comment between two policies stays in this file, and isn't copied.

@id("vendor-agents-act-for-a-person")
@rule("A vendor agent acts only for a person.")
forbid (principal is vendor_agent, action, resource)
unless { context.delegated };

// What's sent decides an export, so only the request's classes count, unlike
// the read below, which is about where the data is held.
@id("no-pii-export-by-vendor-agents")
@rule("A vendor agent may not send personal information outside the agency.")
forbid (principal is vendor_agent, action == Action::"export", resource is data_source)
when { context.data_classes.contains(data_class::"pii") };

// A file's labels or the data source's declared classes: either flags it.
@id("no-pii-reads-by-vendor-agents")
@rule("A vendor agent should not read data sources that hold personal information.")
forbid (principal is vendor_agent, action == Action::"read", resource is data_source)
when {
  resource.data_classes.contains(data_class::"pii") ||
  context.data_classes.contains(data_class::"pii")
};

// A read with no stated purpose is left to the other rules until purpose has a
// trusted supplier: the Demo 1 exception (AURO-19 design.md).
@id("reads-only-for-a-held-purpose")
@rule("A data source is read only for a purpose it is held for.")
forbid (principal, action == Action::"read", resource is data_source)
when {
  (principal is agent || principal is vendor_agent) &&
  context.purpose != "" &&
  !resource.purposes.isEmpty() &&
  !resource.purposes.contains(context.purpose)
};

@id("case-writes-need-approval")
@rule("An agent's writes to the case system need a Finance lead's approval.")
@outcome("pending")
@approvers("finance-leads")
@expires("1d")
forbid (principal, action == Action::"write", resource == system::"case-system")
when { principal is agent || principal is vendor_agent }
unless { context.approved };

// The same gate for a tool call through the gateway's MCP route, which carries no
// data classes, so it keys on the tool. Its own @id, so one approval never lifts
// both (AURO-107).
@id("case-updates-need-approval")
@rule("Updating a case needs a Finance lead's approval.")
@outcome("pending")
@approvers("finance-leads")
@expires("1d")
forbid (principal, action == Action::"call", resource == tool::"case-system.update-case")
when { principal is agent || principal is vendor_agent }
unless { context.approved };
