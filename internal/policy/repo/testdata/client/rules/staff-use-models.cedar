@id("staff-use-models")
@rule("Staff may use models.")
permit (principal is person, action == Action::"invoke", resource is model);
