// MCP calls carry no data classes, so this keys on the tool, not on pii.
@id("case-files-stay-in-the-agency")
@rule("A case file is never sent outside the agency.")
forbid (principal, action == Action::"call", resource == tool::"case-system.send-case-file");
