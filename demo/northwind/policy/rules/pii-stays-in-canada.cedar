@id("pii-stays-in-canada")
@rule("Personal information goes only to models hosted in Canada.")
forbid (principal, action == Action::"invoke", resource is model)
when {
  context.data_classes.contains(data_class::"pii") &&
  resource.residency != "CA"
};
