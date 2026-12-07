// What's sent decides an export, so only the request's classes count, unlike
// no-pii-reads-by-vendor-agents, which is about where the data is held.
@id("no-pii-export-by-vendor-agents")
@rule("A vendor agent may not send personal information outside the agency.")
forbid (principal is vendor_agent, action == Action::"export", resource is data_source)
when { context.data_classes.contains(data_class::"pii") };
