@id("pii-to-approved-model")
@rule("Personal information goes to an approved model.")
@outcome("route")
@route_to("model-x")
forbid (principal, action == Action::"invoke", resource is model)
when { context.data_classes.contains(data_class::"pii") };
// A trailing comment, also left out of the source.
