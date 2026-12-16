# Deviations: AURO-16 serve the agents and MCP servers

## The queries differ from design.md's SQL where sqlc needs them to

- **Rating:** Low
- **What:**
  - `ListAgents` reads `externalId` by left-joining `registry.principal_identity` on the id of the earliest identity, by `created_at`, then `id`, where design.md has `LEFT JOIN LATERAL (SELECT subject ...)`.
  - Both queries cast the enum columns `type` and `source` to `text`, and read the owner's type as `coalesce(o.type::text, '')`, as `decisionlog`'s queries do.
- **Why:** sqlc reads a lateral subquery's column as never NULL, and a cast enum from a left join the same way, so an agent with no identity, or a row with no owner, would fail the scan. The joined table's column is nullable to sqlc, and `NewPrincipalRef` ignores the type when there's no owner id. The rows, their order and the Go interfaces are what design.md says.

## Where agents are registered wasn't settled at the 16 Dec call

- **Rating:** Low
- **What:** Task 0.2 asked the 16 Dec call where agents are registered, in the policy repo or in the console, and who opens the ticket for the registration fields: owner, purpose and review date. The call didn't settle it, so no ticket is opened yet and the question stays open.
- **Why:** It doesn't change AURO-16. The registration fields are a non-goal of this plan (proposal.md), and need a schema and contract change under their own ticket, so no amendment is needed. Whoever settles where agents are registered opens that ticket.
