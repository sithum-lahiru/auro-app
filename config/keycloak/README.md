# Keycloak realm

`auro-realm.json` is imported on every `make up` (ADR-012). It is the laptop identity provider. DAE has its own `auro-realm.dae.json`, covered in [docs/DEPLOYMENT.md](../../docs/DEPLOYMENT.md), because this file has a known password and no TLS. The demo uses Entra.

| What | Value |
|---|---|
| Realm | `auro`, at `http://127.0.0.1:8081/realms/auro` |
| Roles | `admin`, `approver`, `auditor` |
| Client | `auro-registry`, confidential; its secret is `KEYCLOAK_AURO_CLIENT_SECRET` from `.env` |
| ID token | Realm roles in a top-level `roles` claim, from the client's `roles` mapper |
| Redirects | Only `http://127.0.0.1:8080/auth/callback` and `http://127.0.0.1:5173/auth/callback`; sign-out returns to either origin's `/` |
| Admin console | `http://127.0.0.1:8081/admin/`, with `KEYCLOAK_ADMIN_USER` and `KEYCLOAK_ADMIN_PASSWORD` from `.env` |

Fictional Northwind Housing Agency staff, all with the password `northwind-dev`. The UUIDs are fixed because `demo/northwind/seed.sql` (AURO-67) uses them as the seeded people's subjects, so a seeded person who signs in meets their own row and groups. Changing a user's id means changing the seed too.

| User | Role | Subject |
|---|---|---|
| `maya.chen` | `admin` | `a0000000-0000-4000-8000-000000000001` |
| `jordan.blake` | `approver` | `a0000000-0000-4000-8000-000000000002` |
| `priya.nair` | `auditor` | `a0000000-0000-4000-8000-000000000003` |

The registry signs people in against this realm through `config/identity/issuers.yaml`, which reads `KEYCLOAK_PUBLIC_URL` and `KEYCLOAK_AURO_CLIENT_SECRET` from `.env`. Run it with `make run-registry`.

Change the file, not the running realm: `make down && make up` imports it again. Make any role, client or user change in `auro-realm.dae.json` too. Nothing in either file is real.
