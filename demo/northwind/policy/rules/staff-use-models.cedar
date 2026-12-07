@id("staff-use-models")
@rule("Northwind staff may call any model.")
permit (principal is person, action == Action::"invoke", resource is model);
