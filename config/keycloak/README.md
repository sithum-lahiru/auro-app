# Keycloak realm

`auro-realm.json` is imported on every `make up` (ADR-012). It is the laptop identity provider. DAE has its own `auro-realm.dae.json`, covered in [docs/DEPLOYMENT.md](../../docs/DEPLOYMENT.md), because this file has a known password and no TLS. The demo uses Entra.

| What | Value |
|---|---|
| Realm | `auro`, at `http://127.0.0.1:8081/realms/auro` |
| Roles | `admin`, `approver`, `auditor` |
| Client | `auro-registry`, confidential; its secret is `KEYCLOAK_AURO_CLIENT_SECRET` from `.env` |
| Agent client | `intake-agent`, confidential, client credentials only; its secret is `KEYCLOAK_INTAKE_AGENT_SECRET` from `.env`, and its access tokens carry the audience `auro-gateway` (AURO-8) |
| ID token | Realm roles in a top-level `roles` claim, from the client's `roles` mapper |
| Redirects | Only `http://127.0.0.1:8080/auth/callback` and `http://127.0.0.1:5173/auth/callback`; sign-out returns to either origin's `/` |
| Admin console | `http://127.0.0.1:8081/admin/`, with `KEYCLOAK_ADMIN_USER` and `KEYCLOAK_ADMIN_PASSWORD` from `.env` |

Fictional Northwind Housing Agency staff, all with the password `northwind-dev`. The UUIDs are fixed because `demo/northwind/seed.sql` (AURO-67) uses them as the seeded people's subjects, so a seeded person who signs in meets their own row and groups. Changing a user's id means changing the seed too.

| User | Role | Subject |
|---|---|---|
| `maya.chen` | `admin` | `a0000000-0000-4000-8000-000000000001` |
| `jordan.blake` | `approver` | `a0000000-0000-4000-8000-000000000002` |
| `priya.nair` | `auditor` | `a0000000-0000-4000-8000-000000000003` |
| `sam.okafor` | none | `a0000000-0000-4000-8000-000000000004` |
| `lena.ortiz` | none | `a0000000-0000-4000-8000-000000000005` |
| `arjun.mehta` | none | `a0000000-0000-4000-8000-000000000006` |

Sam, Lena and Arjun have no role and are in no group (AURO-185). They can sign in, but the console shows them only its no-role screen, and they approve nothing.

The intake agent is the demo client's own agent. It signs in as itself, with no person, and the gateway names it by its token's `azp`. The seed gives the `intake-agent` principal that subject under this realm's issuer. To get its token:

```bash
curl -s http://127.0.0.1:8081/realms/auro/protocol/openid-connect/token \
  -d grant_type=client_credentials -d client_id=intake-agent \
  -d client_secret=change-me-intake-agent | jq -r .access_token
```

The secret is the placeholder from `deploy/.env.example`; use yours if you changed it. The token lasts five minutes.

The registry signs people in against this realm through `config/identity/issuers.yaml`, which reads `KEYCLOAK_PUBLIC_URL` and `KEYCLOAK_AURO_CLIENT_SECRET` from `.env`. Run it with `make run-registry`.

Change the file, not the running realm: `make down && make up` imports it again. Make any role, client or user change in `auro-realm.dae.json` too. Nothing in either file is real.
