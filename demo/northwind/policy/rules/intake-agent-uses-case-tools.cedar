// The case system's tools, through the gateway's MCP route (AURO-107).
@id("intake-agent-uses-case-tools")
@rule("The intake agent may call the case system's tools.")
permit (principal == agent::"intake-agent", action == Action::"call", resource in system::"case-system");
