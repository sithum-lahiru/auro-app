@id("pii-to-approved-model")
@rule("Personal information goes to a model approved for it.")
@outcome("route")
@route_to("model-y")
forbid (principal, action == Action::"invoke", resource is model)
when {
  context.data_classes.contains(data_class::"pii") &&
  !resource.allowed_data_classes.contains(data_class::"pii")
};
