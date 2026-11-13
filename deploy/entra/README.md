# Entra apps

ADR-013 gives each client's tenant its own set of single-tenant Entra apps. They will ship as a script with a documented admin-consent step. Until it exists, this file is the spec it follows and the record of what the demo tenant has. It never holds a tenant ID, a client ID or a credential.

| App | Demo tenant |
|---|---|
| Auro Connect | Made by hand in the portal and consented. No credential yet |
| Auro console | Made by hand in the portal. Laptop sign-in tested on 6 Nov 2026 (ADR-012) |
| Copilot Studio hook | Not made. It needs a public URL for `cmd/hooks` first |
| Teams bot | Not made |

Every app is "this tenant only", with the app instance property lock on for all properties. New apps had the lock on by default, but the script sets it rather than relying on that.

## Auro Connect

Connect signs in as itself, so it has application permissions only, each granted by admin consent.

| API | Permission | Used for |
|---|---|---|
| Microsoft Graph | `AiEnterpriseInteraction.Read.All` | The Copilot interaction export |
| Microsoft Graph | `SensitivityLabels.Read.All` | The tenant's label catalogue |
| Microsoft Graph | `Files.Read.All` | A referenced file's current label, through `extractSensitivityLabels` |
| Microsoft Graph | `User.Read.All` | Names for the people Connect sees, by Entra object ID |
| Office 365 Management APIs | `ActivityFeed.Read` | Purview audit records, through the `Audit.General` subscription |

- **Credential:** a federated credential from AKS, or a certificate on a VM. Never a client secret.
- **Leftover:** the portal adds delegated `User.Read` to every new app. Connect never signs a person in, so the script leaves it out. The demo tenant still has it.

## Auro console

- **Redirect URIs (Web):** `<AURO_PUBLIC_URL>/auth/callback`. On a laptop that's `http://127.0.0.1:8080/auth/callback` and `http://127.0.0.1:5173/auth/callback`, the same as the Keycloak realm. The portal refuses `http://127.0.0.1` URIs, so these go in through the manifest or Graph.
- **Implicit grant:** off. Sign-in uses the authorization code flow.
- **Credential:** a federated client assertion. A federated credential on the app trusts the deployment's user-assigned managed identity, and the registry sends that identity's token in place of a secret ([cmd/registry](../../cmd/registry/README.md#sign-in-from-an-azure-vm)). The only exception is the time-boxed secret for ADR-012's laptop test. The demo tenant's was deleted after the 6 Nov test.
- **Claims:** the registry reads `oid`, `name` and `roles`, as [issuers.example.yaml](../../config/identity/issuers.example.yaml) shows. The app's `groups` claim isn't configured, so with the example file's `groups: groups` a person's groups are empty. UAT's [issuers.entra.yaml](../../config/identity/issuers.entra.yaml) maps `groups: roles` instead, as the Keycloak realm does, so there a person's groups are their app roles, which the Northwind seed maps to its groups.
- **Assignment required:** off, the portal's default, so anyone in the tenant can sign in with no role. The script should turn it on.

App roles are for users and groups. Their values match the Keycloak realm, so one claim mapping works for both issuers.

| Value | Display name | Description |
|---|---|---|
| `admin` | Administrator | Administers Auro: rules, registry and settings |
| `approver` | Approver | Approves or denies requests that a rule holds for approval |
| `auditor` | Auditor | Reads the decision log and evidence, read-only |

People or groups get a role under Enterprise applications, in the app's Users and groups. The demo tenant has two users assigned: one `admin` and one `approver`.
