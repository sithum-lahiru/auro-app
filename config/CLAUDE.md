# Adopted component config

Each directory here holds the config Auro adopts for one component, read as the component ships it, never forked (ADR-018).

## agentgateway

- **No comment names a variable as `${...}`.** v1.7.0 expands `${NAME}` anywhere in the file, comments included, and won't start on one it can't resolve: it exits with "environment variable not found". Name a variable in a comment without the dollar and braces, as `AGENTGATEWAY_AGENT_CLAIM`. AURO-114's task 0.1 found this.
- **Change both files together.** `config.local.yaml` is `config.yaml` with three differences: the tracing block, the providers, and each model's target. AURO-7's locked `TestTheLaptopsConfigIsTheShippedConfigWithLocalTargets` fails on any other.
