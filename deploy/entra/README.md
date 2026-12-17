# Entra apps

ADR-013 gives each client's tenant its own set of single-tenant Entra apps. They will ship as a script with a documented admin-consent step. Until it exists, this file is the spec it follows. The table records the test tenant, where these apps were first made and tested. UAT and the 1 Dec demo run in a new tenant, the demo tenant (AURO-78), where AURO-122 made AURO-8's apps on 19 Nov 2026, below. This file never holds a tenant ID, a client ID or a credential.

| App | Test tenant |
|---|---|
| Auro Connect | Made by hand in the portal and consented. A self-signed certificate was added by hand for AURO-76 |
| Auro console | Made by hand in the portal. Laptop sign-in tested on 6 Nov 2026 (ADR-012). A federated credential for the AURO-62 dry run's `auro-uat-console`, Assignment required and an auditor, set up on 12 Nov 2026 |
| Copilot Studio hook | Not made. It needs a public URL for `cmd/hooks` first |
| Teams bot | Not made here. AURO-29 made it in the demo tenant on 17 Nov 2026, below |
| Auro gateway | Not made here. AURO-122 made it in the demo tenant on 19 Nov 2026, below |
| Northwind intake agent | Not made here. The demo client's own agent, not an Auro app. AURO-122 made it in the demo tenant on 19 Nov 2026, below. Its walkthrough secret was deleted the same day, and its fallback certificate expires on 7 Dec 2026. AURO-210's UAT walk adds a certificate of its own, expiring within a day, and deletes it after the walk. For a person's sign-in, AURO-20's task 0.2 added the delegated `Gateway.CallForUser` with admin consent on 3 Dec 2026, and `http://localhost` under Mobile and desktop applications on 4 Dec, with public client flows off. It still has no secret |
| Applicant helper's connector app | Not made here. The demo client's app for Copilot Studio's MCP connection, not an Auro app. AURO-122 made it in the demo tenant on 19 Nov 2026, below. Its walkthrough secret and `http://localhost` were deleted the same day |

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
- **The test tenant's certificate:** self-signed, made on 10 Nov 2026, with its public half uploaded under the app's Certificates & secrets. The PEM file with the private key stays outside the repo, and `CONNECT_CERT_PATH` names it ([Connect](../../python/connect/README.md#read-the-demo-tenant-from-a-laptop)). The script will make the certificate and upload it.
- **In the demo tenant:** the app has the five permissions above, all with admin consent. Connect read that tenant from a laptop on 16 Dec 2026 (AURO-124), with a certificate made for that walk only. The certificate was removed from the app the same day and its key was deleted, so the app holds no credential there now, and another run needs a new one.
- **One certificate per deployment.** DAE gets its own, never the laptop's, held as the secret variable `CONNECT_CERTIFICATE` and not as a file ([Deployment](../../docs/DEPLOYMENT.md#connect-on-dae)).
- **Leftover:** the portal adds delegated `User.Read` to every new app. Connect never signs a person in, so the script leaves it out. The test tenant still has it.

## Auro console

- **Redirect URIs (Web):** `<AURO_PUBLIC_URL>/auth/callback`. On a laptop that's `http://127.0.0.1:8080/auth/callback` and `http://127.0.0.1:5173/auth/callback`, the same as the Keycloak realm. The portal refuses `http://127.0.0.1` URIs, so these go in through the manifest or Graph.
- **Implicit grant:** off. Sign-in uses the authorization code flow.
- **Credential:** a federated client assertion. A federated credential on the app trusts the deployment's user-assigned managed identity, and the registry sends that identity's token in place of a secret ([cmd/registry](../../cmd/registry/README.md#sign-in-from-an-azure-vm)). The only exception is the time-boxed secret for ADR-012's laptop test. The test tenant's was deleted after the 6 Nov test.
- **Claims:** the registry reads `oid`, `name` and `roles`, as [issuers.example.yaml](../../config/identity/issuers.example.yaml) shows. The app's `groups` claim isn't configured, so with the example file's `groups: groups` a person's groups are empty. UAT's [issuers.entra.yaml](../../config/identity/issuers.entra.yaml) maps `groups: roles` instead, as the Keycloak realm does, so there a person's groups are their app roles, which the Northwind seed maps to its groups.
- **Token configuration:** the `login_hint` optional claim on ID tokens. Sign-out sends its value as `logout_hint`, so Entra ends the right session without an account picker (AURO-134). Without it, sign-out still works, with the picker.
- **Assignment required:** on in the test tenant, so a person with no role can't sign in. It's off by default in the portal, so the script should turn it on.

App roles are for users and groups. Their values match the Keycloak realm, so one claim mapping works for both issuers.

| Value | Display name | Description |
|---|---|---|
| `admin` | Administrator | Administers Auro: rules, registry and settings |
| `approver` | Approver | Approves or denies requests that a rule holds for approval |
| `auditor` | Auditor | Reads the decision log and evidence, read-only |

People or groups get a role under Enterprise applications, in the app's Users and groups. The test tenant has three users assigned: one `admin`, one `approver`, and, since the AURO-62 dry run on 12 Nov, Priya Nair, the fictional Northwind auditor, as `auditor`.

### UAT

UAT's registry signs in with no secret: it presents the `auro-uat-console` managed identity's token as its client assertion. Set this up once, after `tofu apply`, as an Application Administrator in the demo tenant. Both the app and the identity must be in that tenant.

1. **The federated credential.** In the app's Certificates & secrets, under Federated credentials, add a credential with the Managed Identity scenario, and select `auro-uat-console`. That gives the issuer `https://login.microsoftonline.com/<tenant>/v2.0`, the identity's principal ID as the subject (`tofu output console_identity_principal_id`), and the audience `api://AzureADTokenExchange`. It's the app's only credential.
2. **Assignment required.** In Enterprise applications, the app's Properties, set Assignment required to Yes, so a person with no role can't sign in.
3. **The auditor.** In Users and groups, assign a third user the `auditor` role, for Priya Nair.
4. **Check the trust from the VM.** With `CONSOLE_CLIENT_ID` set as in the [walkthrough](../../demo/northwind/WALKTHROUGH.md), and `TENANT_ID` and `APP_CLIENT_ID` set to the tenant's and the app's IDs:

   ```sh
   assertion=$(curl -s -H Metadata:true "http://169.254.169.254/metadata/identity/oauth2/token?api-version=2018-02-01&resource=api%3A%2F%2FAzureADTokenExchange&client_id=$CONSOLE_CLIENT_ID" |
     sed -n 's/.*"access_token":"\([^"]*\)".*/\1/p')
   curl -s -o /dev/null -w '%{http_code}\n' "https://login.microsoftonline.com/$TENANT_ID/oauth2/v2.0/token" \
     -d grant_type=client_credentials -d client_id="$APP_CLIENT_ID" -d scope=https://graph.microsoft.com/.default \
     -d client_assertion_type=urn:ietf:params:oauth:client-assertion-type:jwt-bearer --data-urlencode client_assertion="$assertion"
   ```

   Pass: `200`. A subject that doesn't match the identity gives `400` with AADSTS70021.
5. **Check the app holds no secret.** On your laptop:

   ```bash
   az ad app show --id "$APP_CLIENT_ID" --query "{passwords: passwordCredentials, keys: keyCredentials}"
   az ad app federated-credential list --id "$APP_CLIENT_ID" --query "[].{subject: subject, audiences: audiences}"
   ```

   Pass: two empty lists, then one credential, whose subject is the identity's principal ID and whose audience is `api://AzureADTokenExchange`.

AURO-123 runs these steps in the demo tenant (AURO-78). The table at the top, and the Credential and Assignment required lines above, record the test tenant, where the AURO-62 dry run ran them on 12 Nov.

## Teams bot

The bot signs in as itself to the Bot Framework, to send cards and to answer a press. It signs no person in, so it has no redirect URI, no API permissions and no app roles.

- **Name:** Auro Teams bot. Single tenant, with the property lock on.
- **Credential:** a client secret with a short expiry, held as the secret variable `TEAMS_BOT_CLIENT_SECRET` and never in a file (AURO-29's `design.md`, decision 6). A managed identity on UAT is a follow-up.
- **One bot per tenant.** The same app and Azure Bot serve DAE and UAT. Only the messaging endpoint moves.

The Azure Bot is an Azure resource, not an Entra app, and the script will make it with the app. Until then, by hand, with the app in the Entra admin centre and the bot in the Azure portal:

1. **The app.** Register `Auro Teams bot` as single tenant with no redirect URI. Under Authentication, Settings, check the app instance property lock is on for all properties, everywhere.
2. **The secret.** Under Certificates & secrets, add a client secret with a short expiry. Copy the value once, straight into the deployment's secret variable.
3. **The Azure Bot.** Create an Azure Bot with these values:

   | Field | Value |
   |---|---|
   | Bot handle | `<bot-name>` |
   | Resource group | `<bot-resource-group>`, its own, so destroying an environment leaves the bot alone |
   | Location | The environment's region |
   | Pricing tier | Free |
   | Type of App | Single Tenant |
   | Creation type | Use existing app registration, with the app's client ID and the tenant ID |

4. **The endpoint.** On the bot, under Settings, Configuration, set the messaging endpoint to the bot's public name with `/api/messages` ([Deployment](../../docs/DEPLOYMENT.md)).
5. **The Teams channel.** Under Settings, Channels, add Microsoft Teams, Commercial, and accept its terms. A person does this, because it accepts Microsoft's channel terms.
6. **Check.** The bot's Overview shows the Free tier and the endpoint, and Channels lists Microsoft Teams as healthy.

In the demo tenant, steps 1 to 5 ran on 17 Nov 2026. The portal turns Direct Line and Web Chat on for a new bot, and neither can be deleted. Delete each one's Default Site, which removes its keys. The demo tenant's were deleted on 17 Nov 2026.

## Auro gateway

The audience of agents' tokens, and who may get one (ADR-013). It only receives tokens, so it has no credential. The gateway checks each token's issuer, audience and signature. Under Entra's claim map it names the agent by `azp`, and on a person's token the person by `oid` (AURO-8, decision 4).

- **Expose an API:** the Application ID URI is the default, `api://<its client ID>`. One delegated scope, `Gateway.CallForUser`, with **Who can consent** set to **Admins only**, so no person can let another app act for them. An agent signing in as itself asks for `api://<its client ID>/.default`. A person's app asks for `api://<its client ID>/Gateway.CallForUser`.
- **Manifest:** `api.requestedAccessTokenVersion` is `2`. Its tokens then have the issuer `https://login.microsoftonline.com/<tenant ID>/v2.0`, its client ID as `aud`, and the calling app as `azp`. A v1.0 token has another issuer and names the app as `appid`, so the gateway refuses it. A person's token also carries `scp` and the person's `oid`. Its `sub` differs for each app a person signs in to, so the gateway never reads it.
- **Token configuration:** the `idtyp` optional claim on access tokens. An app's own token then says `app`, and names no person even if it carries `scp`.
- **Assignment required:** on, in its Enterprise application's Properties. Entra then refuses a token for it to an app that hasn't been granted `Gateway.Call`, with `AADSTS501051`, and to a person who isn't assigned it, with `AADSTS50105`. Without it, any app or person in the tenant gets a token with no role.
- **Credential:** none. The portal's delegated `User.Read` isn't needed, so the script leaves it out.

It has one app role, for users and applications. It allows users because Maya has to be assigned: "Default Access" satisfies Assignment required only while an app exposes no named role.

| Value | Display name | Allowed member types | Description |
|---|---|---|---|
| `Gateway.Call` | Call the gateway | Both (Users/Groups + Applications) | Lets an agent, or a person through an agent, get a token for Auro's gateway |

The gateway's three values are the tenant's v2.0 issuer, its key set at `https://login.microsoftonline.com/<tenant ID>/discovery/v2.0/keys`, and this app's client ID as the audience. Its claim map is Entra's: `azp`, `oid` and `scp`. AURO-122 sets them on UAT. A laptop checks them with the `docker run` in [deploy/compose/README.md](../compose/README.md#check-a-token-from-the-demo-tenant).

## Northwind intake agent

The demo client's own agent, made here so the demo has a real one. The script won't make it, because it isn't Auro's. It acts alone with its certificate, or for a person who signs in to it in a browser (AURO-20, ADR-035).

- **API permissions:** `Gateway.Call` on Auro gateway, as an application permission, and the delegated `Gateway.CallForUser` on Auro gateway, both with admin consent. Nothing else, so the portal's delegated `User.Read` comes off.
- **Redirect URIs (Mobile and desktop applications):** `http://localhost`, for a person's browser sign-in. The client listens on a free port, and Entra ignores a localhost URI's port. It's a Mobile and desktop redirect, not a Web one, because that's what lets the sign-in go through with no secret.
- **Allow public client flows:** No, under Authentication. With it off, Entra treats a device code or a password grant for the app as a confidential client's request and refuses it without a credential: a password-grant request as Maya got `AADSTS7000218` on 4 Dec 2026 (AURO-20, task 0.2). With it on, the password grant gets a token. The intake agent never uses the device code, which the demo tenant's security defaults block anyway (`AADSTS530035`).
- **Credential:** in the demo tenant, a self-signed certificate that expires within a week after the 1 Dec demo, for the gate's fallback to the intake agent (AURO-122, decision 5). Its private key is in Vaultwarden, and under `~/.config/auro/`, mode 600, on the machine that would drive the fallback, and nowhere else. For the laptop test it also gets a client secret that expires within a day, deleted after the test, as ADR-013 allowed for the console's. The fallback certificate expires on 7 Dec 2026, so AURO-210's UAT walk of Model C ([WALKTHROUGH.md](../../demo/northwind/WALKTHROUGH.md#the-script)) adds a certificate of its own. It's self-signed, expires within a day and is added as step 9 below adds the fallback's, with only its public part, and its private key kept as the fallback's is. It's deleted from the app, Vaultwarden and `~/.config/auro/` after the walk. A person's sign-in needs no credential, and the app holds no secret.
- **Its own token:** client credentials, with `scope=api://<Auro gateway's client ID>/.default`. The token's `azp` is this app's client ID, its `roles` hold `Gateway.Call`, and its `idtyp` is `app`. It carries no `scp`, so it names no person. UAT's seed names the intake agent by that client ID, through `auro.seed_intake_agent_client_id`.
- **A person's token:** a browser sign-in, the authorization code flow with PKCE, through azure-identity's `InteractiveBrowserCredential`, with `scope=api://<Auro gateway's client ID>/Gateway.CallForUser`. Its `azp` is this app's client ID, its `scp` holds `Gateway.CallForUser`, its `oid` is the person's object ID, and it has no `idtyp`, so the gateway names the person by `oid`. It also carries `sid`, and `roles` with `Gateway.Call` from the person's own assignment. The app's own token carries `oid` and `sub` too, so only `scp` and `idtyp` tell the two apart, which is what the gateway checks. Each lasted about an hour on 4 Dec 2026.
- **What a person's token doesn't prove:** the sign-in is a public client's, so any program on the person's machine that knows the tenant and this app's client ID gets the same token, which the gateway records as the intake agent ([ADR-035](../../docs/adrs/adr-035-identity-for-agents.md#consequences), AURO-256).

## Applicant helper's connector app

The client that Copilot Studio's MCP connection signs people in with, for the Applicant helper (OAuth 2.0, Manual). It's the demo client's, not Auro's, so the script won't make it.

- **API permissions:** the delegated `Gateway.CallForUser` on Auro gateway, and Microsoft Graph's delegated `offline_access`, so Copilot Studio can refresh a person's token, both with admin consent. Without consent for `offline_access`, the tenant's consent policy decides whether a person's first sign-in stops at "Need admin approval" (AURO-122, decision 10).
- **Redirect URIs (Web):** Copilot Studio's callback URL, which its MCP wizard shows when the connection is made (AURO-114). For a walkthrough, also `http://localhost`, removed afterwards. Entra ignores a localhost URI's port, and the portal accepts `http://localhost`, unlike `http://127.0.0.1`.
- **Credential:** a client secret that only Copilot Studio's connection holds, expiring within a month after the demo. For a walkthrough, a second secret that expires within a day, deleted afterwards.
- **Its token:** a person's, by the authorization code flow, with `scope=api://<Auro gateway's client ID>/Gateway.CallForUser offline_access`, which also brings a refresh token. Its `azp` is this app's client ID, its `scp` holds `Gateway.CallForUser`, and its `oid` is the person's object ID. UAT's seed names the Applicant helper by this app's client ID, through `auro.seed_applicant_helper_client_id`, and the person by their object ID (AURO-118).
- **The connection** keeps Copilot Studio's default, "End user credentials". With "Maker-provided credentials" every call carries the maker's token, and the maker becomes the person.

## Maya

Maya Chen is the person the Applicant helper acts for in Demo 1, and the one the intake agent acts for when she signs in to it (AURO-20). She's assigned `Gateway.Call` on Auro gateway's Enterprise application, under Users and groups, and her tokens come from the connector app.

## Making them in the demo tenant

AURO-122 ran these steps on 19 Nov 2026, with `az` signed in to the demo tenant as a Global Administrator, and saw both refusals. In the demo tenant (AURO-78), not the test tenant, and in this order, so each of Entra's refusals is seen before the grant that lifts it. With `az`, keep each ID and secret in a variable or a mode-600 file under `~/.config/auro/`, and never print one:

1. Make Auro gateway: a single-tenant app registration, then its manifest, app role, Application ID URI, scope, `idtyp` claim and Assignment required. Add yourself as an owner of all three apps, or the portal won't list Auro gateway under API permissions. `az ad app create` doesn't add you, unlike the portal, and makes no Enterprise application, where Assignment required and every grant below live: make one for each app with `az ad sp create --id <its client ID>`.
2. Make Northwind intake agent, with a client secret that expires within a day.
3. Ask for a token for Auro gateway as the intake agent, with the first command in [deploy/compose/README.md](../compose/README.md#check-a-token-from-the-demo-tenant). Entra refuses it with `AADSTS501051`, because the app has no role yet.
4. Add `Gateway.Call` to the intake agent's API permissions, and grant admin consent. With `az`, the consent is an app role assignment, made with Graph's `POST /servicePrincipals/<Auro gateway's Enterprise application object ID>/appRoleAssignedTo`, whose body's `principalId` is the intake agent's Enterprise application object ID. `az ad sp show --id <client ID> --query id -o tsv` gives each. The app registration's object ID, which `az ad app show` and the portal's App registrations call "Object ID", gets `Request_ResourceNotFound` there. `az ad app permission admin-consent` reports success and grants nothing.
5. Make the connector app, with `Gateway.CallForUser` and Graph's `offline_access`, both with admin consent, the `http://localhost` redirect URI, and a client secret that expires within a day. With `az`, each consent is an `oauth2PermissionGrant` with `consentType` `AllPrincipals`, one for each API. Its `clientId` is the connector app's Enterprise application object ID, and its `resourceId` Auro gateway's or Microsoft Graph's, from the same `az ad sp show` as step 4.
6. Run that section up to Maya's token. At its sign-in step, first sign in as a person who isn't assigned to Auro gateway and isn't a Global Administrator. Entra refuses with `AADSTS50105`.
7. Assign Maya `Gateway.Call`, then sign in as her and run the rest of the section. With `az`, it's the same `appRoleAssignedTo` call as step 4, with Maya's user object ID as the `principalId`.
8. Delete the intake agent's secret, and the connector app's day-long secret and `http://localhost` redirect URI. Record the dates in the table above.
9. Add the intake agent's fallback certificate: self-signed, expiring within a week after the demo, and only its public part. `az ad app credential reset --cert @<file> --append` sets the credential's end date to the certificate's. Check: the app lists that certificate and no secret.
10. For a person's sign-in to the intake agent (AURO-20): add the delegated `Gateway.CallForUser` with admin consent, an `oauth2PermissionGrant` as in step 5, and `http://localhost` under Mobile and desktop applications. Leave Allow public client flows at No. Check: a password-grant request for the app as Maya is refused with `AADSTS7000218`, and a browser sign-in as her gets a token with `scp`. AURO-20's task 0.2 did this on 3 and 4 Dec 2026.

Copilot Studio's callback URL and the connection's own secret come later, with AURO-114's connection.
