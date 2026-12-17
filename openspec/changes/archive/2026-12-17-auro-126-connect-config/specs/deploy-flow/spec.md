## ADDED Requirements

### Requirement: Connect's config file reaches its container

Both Coolify files SHALL give `connect` a Compose config at `/etc/auro/connect.toml`, holding the text of `CONNECT_CONFIG_TOML` exactly as written, so a `${NAME}` in it reaches Connect unfilled. Without that text, each file SHALL still render, with only a comment in the config. `scripts/check-connect-config.sh`, run by `make check-deploy`, SHALL check both files.

#### Scenario: Connect unconfigured

- **WHEN** `docker compose --env-file <env example> -f <file> config --format json` runs for each of the two files, with a copy of the env example that has no `CONNECT_CONFIG_TOML` or `CONNECT_CONFIG` line, and neither variable in the environment
- **THEN** it exits 0, `services.connect.configs` mounts `connect_config` at `/etc/auro/connect.toml`, `configs.connect_config.content` is one line starting with `#`, and `services.connect.environment.CONNECT_CONFIG` is empty

#### Scenario: the text as written

- **WHEN** the same command runs with `CONNECT_CONFIG_TOML` set in the environment to a Northwind config whose credential is `pem = "${CONNECT_CERTIFICATE}"`, and `CONNECT_CERTIFICATE` set to `northwind-probe`
- **THEN** `configs.connect_config.content`, with each `$$` read as `$`, is that text exactly, and doesn't hold `northwind-probe`

#### Scenario: DAE comes up unconfigured (walkthrough)

- **WHEN** DAE's Compose resource is deployed from `AURO-126/kasun/ConnectConfig` with no `CONNECT_CONFIG_TOML` in Coolify and `CONNECT_CONFIG` empty
- **THEN** every service is running, `connect` is healthy, its log has no `connect.run` line, and in Coolify's terminal for `connect`, `grep -c -v '^#' /etc/auro/connect.toml` prints `0`

#### Scenario: the certificate's name reaches Connect (walkthrough)

- **WHEN** `CONNECT_CONFIG_TOML` holds DAE's config as a Literal, multiline variable, `CONNECT_CERTIFICATE` holds the placeholder `northwind-probe`, `CONNECT_CONFIG` is still empty, and DAE is redeployed
- **THEN** in Coolify's terminal for `connect`, `grep -c -F 'pem = "${CONNECT_CERTIFICATE}"' /etc/auro/connect.toml` prints `1`, and `grep -c -F northwind-probe /etc/auro/connect.toml` prints `0`

#### Scenario: DAE reads the tenant (walkthrough)

- **WHEN** `CONNECT_CERTIFICATE` holds DAE's own certificate, the other Connect values are set as `docs/DEPLOYMENT.md` says, `CONNECT_CONFIG` is `/etc/auro/connect.toml`, and DAE is redeployed
- **THEN** `connect` stays healthy, and within 5 minutes logs a `connect.run` line with `kind` `interaction_export` and `outcome` `ok`, and the `outcome` of the first `labels` and `audit` runs is written in `deviations.md`

#### Scenario: UAT comes up unconfigured (walkthrough)

- **WHEN** the tech lead deploys to UAT the first release that carries this, with no `CONNECT_CONFIG_TOML` in UAT's Coolify
- **THEN** every service is running, `connect` is healthy, and its log has no `connect.run` line

#### Scenario: UAT reads the tenant (walkthrough)

- **WHEN** UAT's Connect values, its own certificate, its config text and `CONNECT_CONFIG` are set by the same steps as DAE's, and UAT is redeployed
- **THEN** `connect` stays healthy, and within 5 minutes logs a `connect.run` line with `kind` `interaction_export` and `outcome` `ok`
