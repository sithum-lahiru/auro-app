// Northwind's own pack, origin custom: who may do what, and where personal
// information may go. Nothing here is real. Each policy is one registry.rule,
// its whole text the rule's condition in seed.sql.

@id("intake-agent-uses-models")
@rule("The intake agent may call any model.")
permit (principal == agent::"intake-agent", action == Action::"invoke", resource is model);

@id("intake-agent-writes-cases")
@rule("The intake agent may write to the case system.")
permit (principal == agent::"intake-agent", action == Action::"write", resource == system::"case-system");

@id("staff-use-models")
@rule("Northwind staff may call any model.")
permit (principal is person, action == Action::"invoke", resource is model);

@id("finance-reads")
@rule("Finance leads may read any data source.")
permit (principal in group::"finance-leads", action == Action::"read", resource is data_source);

// Delegation checks the person too, so that person's own access still decides.
@id("vendor-agents-read-for-a-person")
@rule("A vendor agent may read data sources for the person it acts for; that person's own access still decides.")
permit (principal is vendor_agent, action == Action::"read", resource is data_source);

// An allow-list, so phi, pci and any class added later stay closed.
@id("staff-read-public-and-internal")
@rule("Northwind staff may read data sources that hold only public or internal data.")
permit (principal is person, action == Action::"read", resource is data_source)
when {
  [data_class::"public", data_class::"internal"].containsAll(resource.data_classes) &&
  [data_class::"public", data_class::"internal"].containsAll(context.data_classes)
};

@id("pii-stays-in-canada")
@rule("Personal information goes only to models hosted in Canada.")
forbid (principal, action == Action::"invoke", resource is model)
when {
  context.data_classes.contains(data_class::"pii") &&
  resource.residency != "CA"
};

// The case system's tools, through the gateway's MCP route (AURO-107).
@id("intake-agent-uses-case-tools")
@rule("The intake agent may call the case system's tools.")
permit (principal == agent::"intake-agent", action == Action::"call", resource in system::"case-system");

// Names the Applicant helper alone, so other vendor agents still only read.
@id("applicant-helper-uses-case-tools")
@rule("The Applicant helper may call the case system's tools for the person it acts for.")
permit (principal == vendor_agent::"applicant-helper", action == Action::"call", resource in system::"case-system");

// Delegation checks the person too. Only on the person's side of an agent's call,
// so a person calling alone stays no_permit. Every person, until a case-worker
// group exists: a Demo 1 simplification.
@id("people-call-case-tools-through-an-agent")
@rule("A person may call the case system's tools through an agent acting for them.")
permit (principal is person, action == Action::"call", resource in system::"case-system")
when { context.delegated };

// MCP calls carry no data classes, so this keys on the tool, not on pii.
@id("case-files-stay-in-the-agency")
@rule("A case file is never sent outside the agency.")
forbid (principal, action == Action::"call", resource == tool::"case-system.send-case-file");
