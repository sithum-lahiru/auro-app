// case-writes-need-approval's gate, for a tool call through the gateway's MCP
// route, which carries no data classes, so it keys on the tool. Its own @id, so
// one approval never lifts both (AURO-107).
@id("case-updates-need-approval")
@rule("Updating a case needs a Finance lead's approval.")
@outcome("pending")
@approvers("finance-leads")
@expires("1d")
forbid (principal, action == Action::"call", resource == tool::"case-system.update-case")
when { principal is agent || principal is vendor_agent }
unless { context.approved };
