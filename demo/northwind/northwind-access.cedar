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
