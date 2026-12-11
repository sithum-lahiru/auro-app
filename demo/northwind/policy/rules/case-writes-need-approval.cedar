@id("case-writes-need-approval")
@rule("An agent's writes to the case system need a Finance lead's approval.")
@outcome("pending")
@approvers("finance-leads")
@expires("1d")
forbid (principal, action == Action::"write", resource == system::"case-system")
when { principal is agent || principal is vendor_agent }
unless { context.approved };
