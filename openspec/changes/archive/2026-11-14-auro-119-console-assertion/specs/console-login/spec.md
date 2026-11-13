# Console login

## MODIFIED Requirements

### Requirement: Configuration fails closed

The registry binary SHALL refuse to serve without a complete configuration, naming what is missing, SHALL read the issuer file strictly, and SHALL ask nothing new of its other modes. Scenarios marked "(unit test)" in this spec are the implementer's tests, not locked tests.

#### Scenario: a missing value

- **WHEN** the registry starts to serve with `AURO_PUBLIC_URL`, `AURO_ISSUERS_FILE` or `DATABASE_URL` unset
- **THEN** it exits non-zero and its output names the variable

#### Scenario: other modes need none of it

- **WHEN** `registry -version` runs with no env, or `registry -migrate` runs with only `AURO_MIGRATE_DATABASE_URL` set to a reachable database
- **THEN** each exits 0

#### Scenario: an unknown field

- **WHEN** the issuer file holds a field this design does not define
- **THEN** the registry exits non-zero and its output names the field

#### Scenario: an unset name in the file

- **WHEN** the issuer's `url` or `client_id` holds `${NAME}` and `NAME` is unset or empty
- **THEN** the registry exits non-zero and its output names `NAME`

#### Scenario: a missing secret

- **WHEN** the issuer's credential names an env var that is empty
- **THEN** the registry exits non-zero and its output names that env var, and never a secret value

#### Scenario: an unsupported credential

- **WHEN** an issuer's credential is `{ kind: assertion }` with no `source`, or with a `source` other than `azure_vm`
- **THEN** the registry exits non-zero, and its output names `assertion` and the issuer's `credential.source`

#### Scenario: an assertion with no identity

- **WHEN** the login issuer's credential is `{ kind: assertion, source: azure_vm, env: NAME }` and `NAME` is unset or empty
- **THEN** the registry exits non-zero and its output names `NAME`

#### Scenario: plain HTTP away from this machine

- **WHEN** `AURO_PUBLIC_URL` is `http://auro.northwind.test`
- **THEN** the registry exits non-zero and names `AURO_PUBLIC_URL`, while `http://127.0.0.1:<port>` starts

#### Scenario: plain HTTP to an issuer away from this machine

- **WHEN** the issuer's `url` is `http://keycloak.northwind.test/realms/auro`
- **THEN** the registry exits non-zero and names the issuer's `url`, while an issuer at `http://127.0.0.1:<port>` starts

#### Scenario: the example file stays valid (unit test)

- **WHEN** `config/identity/issuers.example.yaml` is parsed
- **THEN** it parses, with the Entra block's subject claim as `oid` and its credential as an `azure_vm` assertion

#### Scenario: the Entra file in the image stays valid (unit test)

- **WHEN** `config/identity/issuers.entra.yaml` is checked with fictional values for every `${NAME}` it holds
- **THEN** the check passes, `login` is `entra`, and the file holds no tenant ID, client ID or secret

## ADDED Requirements

### Requirement: A deployed console signs in with an assertion, not a secret

When the login issuer's credential is an assertion, the code exchange SHALL authenticate the client with a fresh token from the named source, sent as an RFC 7523 client assertion, and SHALL send no client secret.

#### Scenario: the token request

- **WHEN** a callback with a matching state exchanges its code, and the login issuer's credential is an assertion whose source returns `northwind-assertion-0001`
- **THEN** the token request's body holds `client_id`, `code`, `code_verifier`, `client_assertion_type=urn:ietf:params:oauth:client-assertion-type:jwt-bearer` and `client_assertion=northwind-assertion-0001`, and no `client_secret`

#### Scenario: a fresh assertion each time

- **WHEN** two sign-ins complete one after the other
- **THEN** the source was asked for an assertion once for each code exchange, and never at start-up or at `/auth/login`

#### Scenario: the source fails

- **WHEN** the source returns an error, or doesn't answer within the issuer timeout
- **THEN** the callback answers the same failure page as any other, no session cookie is set, no row is added to `auth.session`, and the token endpoint is never called

#### Scenario: the failure is logged without the token

- **WHEN** the source fails
- **THEN** the registry logs one `identity.assertion_failed` line at warn with the source's name and the metadata service's HTTP status when there is one, and no log line holds an assertion, a token or a response body

### Requirement: The VM's identity gives the assertion

The `azure_vm` source SHALL get each assertion from the VM's instance metadata service, for the user-assigned identity whose client ID the credential's env var holds, with the audience a federated credential on an Entra app trusts.

#### Scenario: the metadata request

- **WHEN** the source is asked for an assertion with the client ID `00000000-0000-4000-8000-0000000000c1`
- **THEN** it sends one `GET` to `/metadata/identity/oauth2/token` with the header `Metadata: true` and the query `api-version=2018-02-01`, `resource=api://AzureADTokenExchange` and `client_id=00000000-0000-4000-8000-0000000000c1`, and returns the answer's `access_token`

#### Scenario: no proxy

- **WHEN** `HTTP_PROXY` and `HTTPS_PROXY` point at a recording proxy, and the source asks a metadata address that isn't loopback and answers nothing
- **THEN** the proxy receives no request, and the source returns a connection error within its context's deadline

#### Scenario: a refusal from the metadata service

- **WHEN** the metadata service answers 400, 404 or 500, or answers 200 with no `access_token`
- **THEN** the source returns an error naming the status, and the error holds no part of the response body
