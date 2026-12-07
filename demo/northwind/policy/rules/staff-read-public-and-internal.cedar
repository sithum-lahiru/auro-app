// An allow-list, so phi, pci and any class added later stay closed.
@id("staff-read-public-and-internal")
@rule("Northwind staff may read data sources that hold only public or internal data.")
permit (principal is person, action == Action::"read", resource is data_source)
when {
  [data_class::"public", data_class::"internal"].containsAll(resource.data_classes) &&
  [data_class::"public", data_class::"internal"].containsAll(context.data_classes)
};
