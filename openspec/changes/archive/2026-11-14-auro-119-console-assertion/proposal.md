Tier: T2

# AURO-119: console sign-in with a federated client assertion

Plane: AURO-119, "Console sign-in on UAT with a federated client assertion, no secret". Author: Thahsan (`mthahzan`). Reviewer: Thahsan. On 13 Nov 2026 the tech lead waived ADR-008's independent review for this ticket, so it reaches `develop` before the frozen branch (ADR-008, Exceptions, added by #256). Thahsan reviews this plan and writes its locked tests, and the `approvals` check fails on the plan PR and the final PR. Sub PRs keep a second reader. The design was first written by Kasun, as groups 2 and 3 of AURO-62's first draft (#132, `40456a98`), and passed that plan's review.

## Problem

Nobody can sign in to UAT. The demo on Tue 1 Dec runs there, and every scene starts in the console.

- **The credential isn't built.** No deployed console may use a client secret (ADR-013). The registry parses `credential: { kind: assertion }` and then refuses to sign in with it (`internal/identity/config.go:149-151`).
- **The image has no Entra issuer file.** It carries only Keycloak's, `/etc/auro/issuers.yaml`.
- **`client_id` can't come from the env.** Only `url` expands `${NAME}`, so the demo tenant's console app ID would have to be in the repo or the image.

AURO-62's UAT compose file already names what this change provides: `AURO_ISSUERS_FILE=/etc/auro/issuers.entra.yaml`, with `ENTRA_TENANT_ID`, `ENTRA_CONSOLE_CLIENT_ID` and `AURO_CONSOLE_IDENTITY_CLIENT_ID`. On 10 Nov this work moved out of AURO-62 into its own T2 ticket, and AURO-62 depends on it.

Who has it: everyone signing in to UAT, and AURO-62, whose task 7.2 is UAT's first sign-in. Why now: it has to be on `develop` before the tech lead cuts the frozen branch on Wed 18 Nov, and ADR-003 wants identity tested on UAT before the code freeze on Thu 26 Nov.

Tier T2: it changes the sign-in path and the `console-login` spec. Auth changes are on ADR-007's stop-and-amend list.

## Non-goals

- **Azure, Entra and Coolify.** AURO-62 creates the console identity, assigns it to the VM, sets the console app's federated credential and redirect URI, and sets UAT's values.
- **Other sources.** Only `azure_vm`. AKS workload identity comes with prod (ADR-010), as another source behind the same interface.
- **Other binaries.** The gateway doesn't read the issuer file or call `Check` (AURO-8's proposal). Connect's credential is AURO-76's.
- **A certificate on the console app.** ADR-013 doesn't allow one.
- **Laptops and DAE.** `config/identity/issuers.yaml` and the image's default `AURO_ISSUERS_FILE` don't change, so they never take the new path.
- **Any schema, migration, TypeSpec or `.proto` change.**

## Blast radius

| Kind | Touched |
|---|---|
| Modules (Go) | `internal/identity`: `credential.source`, `${NAME}` in `client_id`, `AssertionSource`, `Sources`, `Logged`, the new `Check` signature, and `Exchange` sending an assertion. New `internal/azurevm`, the metadata service adapter. `cmd/registry/config.go` wires the `azure_vm` source |
| Lint | `.golangci.yml`: `internal/azurevm` joins the `no-http-in-domain` exceptions (ADR-028) |
| Config | New `config/identity/issuers.entra.yaml`. `config/identity/issuers.example.yaml`'s Entra block and comments |
| Image | `cmd/registry/Dockerfile` copies `issuers.entra.yaml` to `/etc/auro/` beside `issuers.yaml` |
| Docs | `cmd/registry/README.md`, `deploy/entra/README.md`'s console credential line, and ADR-028's list of `net/http` exceptions, which gains `internal/azurevm` as a client of the VM's metadata service |
| Specs | `console-login`: one modified requirement, two added |
| Endpoints | None new. `/auth/callback`'s code exchange sends an assertion when the issuer file says so |
| Logs | New `identity.assertion_failed`, at warn |
| Tables, jobs, flags | None |
| Dependencies | None. `internal/azurevm` uses `net/http` alone, with no Azure SDK |

## Other plans

- **AURO-62** (Kasun, demo environment). Depends on this change. Its compose file names this change's issuer file and three env variables, and its plan follows by plan PR if any name changes here. Its group 1 checks, from a container on the VM, that the metadata service answers. Its task 7.2 is this change's first real sign-in.
- **AURO-64** (Kishon, demo console). Adds `AURO_EVIDENCE_DIR` to `loadConfig` in `cmd/registry/config.go`. This change edits the `Check` call in `newHandler`, a different hunk, so the merge is small. Whichever lands second resolves it.
- **AURO-18** (Thahsan, Authorizer server). Adds an `envoy-in-the-adapter-only` rule to `.golangci.yml` just above `no-http-in-domain`. This change adds one line to `no-http-in-domain`'s exceptions. Its design also notes that `internal/identity`'s claim mapping is the assertion ticket's to change. This change leaves the claim mapping alone.
- **AURO-76** (Piyal, Copilot activity). Adds to `cmd/registry/config.go` (imports, `loadConfig`, and the end of `newHandler`), `cmd/registry/config_test.go` and `cmd/registry/README.md`. In `config.go`, the function bodies should merge cleanly, but both changes add imports right after `internal/auth`, so the import block will likely conflict. The README and `config_test.go`, which tasks 2.2 and 2.3 also touch, may conflict too. Whichever lands second resolves it.
- **AURO-8 and AURO-25.** Neither imports `internal/identity` nor reads the issuer file.
- **AURO-4** (threat model). AURO-62 already records that any container on the UAT VM can get the console identity's token.
