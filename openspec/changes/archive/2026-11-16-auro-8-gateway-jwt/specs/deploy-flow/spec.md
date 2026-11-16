# deploy-flow

## RENAMED Requirements

- FROM: `### Requirement: The gateway on DAE has no public address and no real credentials`
- TO: `### Requirement: The gateway on DAE has no public address, and real credentials only behind the checks`

## MODIFIED Requirements

### Requirement: The gateway on DAE has no public address, and real credentials only behind the checks

`deploy/compose/coolify.yaml` SHALL run `agentgateway` from the `auro-agentgateway` image at `IMAGE_TAG`, with no published port and nothing that asks Coolify for a domain. Only `agentgateway` SHALL carry the provider credential variables. On DAE they SHALL hold placeholders until the deployed gateway checks every caller's token and asks the Authorizer about every call, and SHALL hold real values only after that, in the order `gateway-decisions`' "DAE gets real provider credentials only behind the checks" sets.

A person runs the "(walkthrough)" scenarios, in this order, from "Adding the gateway to the running DAE" in `docs/DEPLOYMENT.md`, and the call with a token from the steps AURO-8 adds after it. The others are locked.

#### Scenario: no way in from outside

- **WHEN** `docker compose --env-file deploy/compose/coolify.env.example -f deploy/compose/coolify.yaml config --format json` runs
- **THEN** `services.agentgateway` uses the `auro-agentgateway` image with `pull_policy: always` and `restart: unless-stopped`, and has no `ports`, no `labels`, no `command`, and no environment variable whose name starts with `SERVICE_FQDN_` or `SERVICE_URL_`

#### Scenario: only the gateway holds the credentials

- **WHEN** the same command runs
- **THEN** `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `AZURE_CLIENT_SECRET` and `SESSION_KEY` appear in `services.agentgateway.environment` and in no other service's

#### Scenario: the gateway stays up (walkthrough)

- **WHEN** DAE is deployed with the six provider values as `coolify.env.example` has them and a session key from `openssl rand -hex 32`
- **THEN** Coolify shows `agentgateway` running with no restarts, its log holds no "no session key configured", and Coolify's `AGENTGATEWAY_SESSION_KEY` isn't the example's 64 zeros

#### Scenario: nothing answers from the internet (walkthrough)

- **WHEN** Coolify's page for `auro-dae` is read, and `curl -m 5 http://<address>:4000/v1/models` runs from a laptop, with the DAE server's public address from Coolify's Servers page
- **THEN** `agentgateway` has no domain, and the request fails to connect

#### Scenario: a call from inside reaches the providers (walkthrough)

- **WHEN** the provider values are still placeholders, the runbook's say-hello request, a Python one-liner because the image has no `curl`, is sent from the `connect` container to `http://agentgateway:4000/v1/chat/completions` once without a token, then with the intake agent's token from `http://keycloak:8080` once for `model-x` and once for `model-y`, and the same container resolves `agentgateway`
- **THEN** `agentgateway` resolves to an address `docker inspect` gives the gateway's own container, and the first request returns HTTP 401. With the token, `model-x` reaches OpenAI and returns HTTP 401 with OpenAI's JSON error, and `model-y` returns HTTP 500 "backend authentication failed", because both hold placeholders

#### Scenario: what else reaches it is recorded (walkthrough)

- **WHEN** `docker inspect` on the DAE host lists the networks and addresses of the `agentgateway` container, and a throwaway container attached to each of those networks, outside `auro-dae`, tries ports 4000, 15000, 15020 and 15021 at the container's address on that network
- **THEN** each network and whether each port answered is written on AURO-8's ticket and TM-AZ-1, before AURO-8 puts real credentials on DAE
