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
