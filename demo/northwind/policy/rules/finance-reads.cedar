@id("finance-reads")
@rule("Finance leads may read any data source.")
permit (principal in group::"finance-leads", action == Action::"read", resource is data_source);
