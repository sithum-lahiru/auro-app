# ADR-001: Use AI Coding Agents

## Status

Accepted

## Date

2026-10-30

## Decision

The team uses Claude Code. Developers write the code with AI at their side, and they own every line.

- Agents may draft, refactor, explain and suggest. Generating a whole module and skimming it is not acceptable.
- A developer must be able to explain any line in their diff. "Explain it or it doesn't merge."
- Agents never merge.
- Real client data, secrets and personal information never go into prompts.
- Request-path code pairs with the tech lead, who also reviews it. CODEOWNERS enforces the review.
- Pull requests use the template: what the agent did, what I did, what I checked.

ADR-007 covers how a change moves from idea to merge, and ADR-008 covers how it's independently checked.

### Guidance in the repo

- `AGENTS.md` and `CLAUDE.md` hold the architecture, conventions, commands and do-nots.
- `.claude/skills/` holds repo skills, and `.claude/agents/` holds repo agents.
- `.claude/settings.json` and `.claude/hooks/` set hard limits on what an agent can do.
- Skills help, and automated checks enforce. A rule that must hold lives in CI, CODEOWNERS or repository rulesets. A skill catches problems earlier and explains them.

## Overrides

- Sprint plan, ways of working: the agentic loop and the stages of AI use. The developer implements, where the pack has the agent draft the code and tests, and acceptance tests come from a separate agent.

## Rationale

Engineers who never touch the code write worse plans, can't argue with an AI's answer, and can't debug what they own. Juniors learn by implementing and being reviewed, and this team has two interns and three people new to the stack. Agents still add speed and act as a tutor, while developers stay accountable for what merges. A developer can skip a skill, so skills can't be what protects the rules.

## Consequences

- People understand the code they ship and can debug it.
- The speedup per ticket is modest compared with agents writing everything.
- Repo guidance has to be kept current, or agents will follow stale rules.
- Skills restate ADRs, so changing an ADR can mean changing a skill.

## Alternatives Considered

- Agents implement and developers review: rejected, for the reasons above.
