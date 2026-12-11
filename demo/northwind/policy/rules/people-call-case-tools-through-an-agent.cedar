// Delegation checks the person too. Only on the person's side of an agent's call,
// so a person calling alone stays no_permit. Every person, until a case-worker
// group exists: a Demo 1 simplification.
@id("people-call-case-tools-through-an-agent")
@rule("A person may call the case system's tools through an agent acting for them.")
permit (principal is person, action == Action::"call", resource)
when { context.delegated && resource in [tool::"case-system.search-cases", tool::"case-system.update-case"] };
