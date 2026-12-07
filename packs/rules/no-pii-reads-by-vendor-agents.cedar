// A file's labels or the data source's declared classes: either flags it.
@id("no-pii-reads-by-vendor-agents")
@rule("A vendor agent should not read data sources that hold personal information.")
forbid (principal is vendor_agent, action == Action::"read", resource is data_source)
when {
  resource.data_classes.contains(data_class::"pii") ||
  context.data_classes.contains(data_class::"pii")
};
