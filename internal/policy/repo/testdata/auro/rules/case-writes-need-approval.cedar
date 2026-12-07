@id("case-writes-need-approval")
@rule("An agent's case write waits for a person's approval.")
@outcome("pending")
forbid (principal is agent, action == Action::"write", resource is data_source);
