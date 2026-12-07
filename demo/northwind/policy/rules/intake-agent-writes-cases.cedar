@id("intake-agent-writes-cases")
@rule("The intake agent may write to the case system.")
permit (principal == agent::"intake-agent", action == Action::"write", resource == system::"case-system");
