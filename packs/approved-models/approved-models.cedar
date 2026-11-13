// Approved models: Auro's default model rules, for every principal (AURO-73).
// Routes run before every other rule, and model-approval then runs on the
// target. Each policy is one registry.rule, its whole text the rule's condition.

@id("pii-to-approved-model")
@rule("Personal information goes to a model approved for it.")
@outcome("route")
@route_to("model-y")
forbid (principal, action == Action::"invoke", resource is model)
when {
  context.data_classes.contains(data_class::"pii") &&
  !resource.allowed_data_classes.contains(data_class::"pii")
};

// approval is the current registry.model_approval's status, or "none".
@id("model-approval")
@rule("A model takes traffic only while it is approved, and only the data classes its approval allows.")
forbid (principal, action == Action::"invoke", resource is model)
unless {
  resource.approval == "approved" &&
  resource.allowed_data_classes.containsAll(context.data_classes)
};
