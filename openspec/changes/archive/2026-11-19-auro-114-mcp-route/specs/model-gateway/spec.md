## REMOVED Requirements

### Requirement: Only the model port is reachable

**Reason**: The gateway gains a second listener, for MCP, on port 4002 (AURO-114).

**Migration**: `mcp-route`'s "Only the model and MCP ports are published on a laptop" replaces it, with port 4002 beside 4000 and the same rule for the admin, stats and readiness ports.
