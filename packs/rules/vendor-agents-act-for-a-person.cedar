@id("vendor-agents-act-for-a-person")
@rule("A vendor agent acts only for a person.")
forbid (principal is vendor_agent, action, resource)
unless { context.delegated };
