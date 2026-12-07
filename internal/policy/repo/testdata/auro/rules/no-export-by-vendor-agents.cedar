// A vendor agent sends nothing outside the agency. This comment isn't part of
// the rule's source or hash.
@id("no-export-by-vendor-agents")
@rule("A vendor agent may not export.")
forbid (principal is vendor_agent, action == Action::"export", resource is data_source);
