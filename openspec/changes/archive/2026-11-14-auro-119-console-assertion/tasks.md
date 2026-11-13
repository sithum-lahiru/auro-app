# Tasks: AURO-119 console sign-in with a federated client assertion

Two groups, each under 600 changed lines excluding locked tests, as stacked sub PRs into `AURO-119/mthahzan/ConsoleAssertion`. Group 2 stacks on group 1 for `Sources` and `Logged`. Merge `develop` into the feature branch daily.

## 1. The assertion credential (`-Assertion`)

- [x] 1.1 `internal/identity`: `credential.source`, the secret and assertion rules at load, and `${NAME}` in `client_id`, with the expanded value used for the authorize URL, the token request and the audience check. Unit tests. Check: the no-source and unset-name scenarios pass, and AURO-71's locked `config_test.go` still passes
- [x] 1.2 `AssertionSource`, `Sources`, `Logged` and the new `Check` signature, refusing an unknown source and an empty identity env var. `Exchange` sends the assertion and no secret, and fails as `ErrExchange` before the token endpoint when the source fails. `cmd/registry` passes an empty `identity.Sources{}` until group 2. Unit tests use a fake source and a recording token endpoint. Check: the token-request, fresh-assertion, source-fails and logged-without-the-token scenarios pass
- [x] 1.3 `config/identity/issuers.example.yaml`'s Entra block and comments, and the new `config/identity/issuers.entra.yaml`. Check: both "(unit test)" file scenarios pass, and `make check` passes with every AURO-71 locked test green

## 2. The VM's identity in the registry (`-AzureVM`)

- [x] 2.1 `internal/azurevm`, with `StatusError.HTTPStatus`, unit tests against a fake metadata server, `"!**/internal/azurevm/**"` in `no-http-in-domain`'s exceptions in `.golangci.yml`, and `internal/azurevm` in ADR-028's list of those exceptions, as a client of the VM's metadata service. Check: the metadata-request, no-proxy and refusal scenarios pass, and golangci-lint still refuses `net/http` in any other new package under `internal/`
- [x] 2.2 `cmd/registry/config.go`: the `azure_vm` source wrapped in `identity.Logged`. `cmd/registry/Dockerfile` copies `issuers.entra.yaml` to `/etc/auro/`. Check: `docker run` of the image with `AURO_ISSUERS_FILE=/etc/auro/issuers.entra.yaml` and fictional values for the three variables gets past config to the database
- [x] 2.3 Docs: `cmd/registry/README.md` on signing in from an Azure VM, and `deploy/entra/README.md`'s console credential line recording the assertion as built. Check: no doc still says the registry refuses an assertion

## 3. Close

- [x] 3.1 Final PR into `develop` by the morning of Wed 18 Nov, archiving the change. Tell Kasun it's on `develop` for AURO-62's task 7.2
