# Deployment

Nothing deploys automatically (ADR-003). A person dispatches `deploy.yml`, which builds and scans the images, pushes them, asks Coolify to pull, and passes only once the environment reports the version it built. DAE is the only environment today.

| Thing | DAE |
|---|---|
| Console and API | `https://auro-dae.typeb-lab.online`, the `registry` service on port 8080 |
| Keycloak | `https://auro-dae-auth.typeb-lab.online`, the `keycloak` service on port 8080 |
| Internal services | `connect`, `evidence` and `redact` on port 8000, with no domain |
| Migrations | `migrate`, from the registry image, runs on every deploy and exits. `registry` starts only once it has exited 0 |
| Coolify Compose resource | `auro-dae`, from `develop`, using `deploy/compose/coolify.yaml` |
| Coolify Postgres | `auro-dae-postgres`, Postgres 16, a native resource. It holds the `keycloak` and `auro` databases |
| GitHub environment | `dae` |
| Image tag | `:dae`, moved by each deploy |

All eight images are pushed. Authorizer, hooks and teams-bot aren't run yet, because they exit straight away until their tickets land.

## First-time setup

Do these in order, because later steps depend on earlier ones.

1. **Registry login in GitHub.** Add the repo secrets `REGISTRY_USERNAME` and `REGISTRY_PASSWORD`, from Vaultwarden.
2. **Make the images exist.** Run the workflow from `develop` with `deploy` unticked. A Coolify resource created before this only gets `manifest unknown`.
3. **Registry login on the Coolify host.** There are no anonymous pulls, so run `docker login registry.typeb-lab.online` on the host if it hasn't been done for another app.
4. **Postgres.** Create a PostgreSQL 16 resource called `auro-dae-postgres` and turn on scheduled backups. Then create Keycloak's login and database in its terminal, using the resource's own user if it isn't `postgres`. `\password` asks for the password, which is `KEYCLOAK_DB_PASSWORD`, and sends only a hash of it, so it stays out of the terminal's history and the server's logs:

   ```bash
   psql -U postgres -c "CREATE ROLE keycloak LOGIN"
   ```

   ```bash
   psql -U postgres -c '\password keycloak'
   ```

   ```bash
   psql -U postgres -c "CREATE DATABASE keycloak OWNER keycloak"
   ```

   Then create Auro's database, run the bootstrap in it, and create the logins the `migrate` and `registry` services use, the same way. The bootstrap is `internal/db/bootstrap.sql`: open `psql` on the new database, paste the file in, then quit with `\q` before the next command. It is safe to run again. In step 6, the migrate login's password goes into `AURO_MIGRATE_DATABASE_URL`, and the registry login's into `DATABASE_URL`.

   ```bash
   psql -U postgres -c "CREATE DATABASE auro"
   ```

   ```bash
   psql -U postgres -d auro
   ```

   ```bash
   psql -U postgres -c "CREATE ROLE auro_migrate_login LOGIN IN ROLE auro_migrate"
   ```

   ```bash
   psql -U postgres -c '\password auro_migrate_login'
   ```

   ```bash
   psql -U postgres -c "CREATE ROLE auro_registry_login LOGIN IN ROLE auro_registry"
   ```

   ```bash
   psql -U postgres -c '\password auro_registry_login'
   ```

   Each other service's login comes with the ticket that gives it a database URL.

5. **The Compose resource.** Create a Docker Compose resource called `auro-dae`, pointed at this repo, `develop` and `deploy/compose/coolify.yaml`. Enable Connect To Predefined Network so Keycloak and `migrate` can reach Postgres. Pick the Docker Compose build pack at the start: it can't be changed later, and a Dockerfile build pack fails on this file.
6. **Values.** Paste `deploy/compose/coolify.env.example` into the resource's environment variables, mark the secrets as secret, and replace every `change-me` value. `AURO_MIGRATE_DATABASE_URL` and `DATABASE_URL` carry the two logins' passwords and the same host as `KEYCLOAK_DB_URL`. Keep a copy of each secret in Vaultwarden.
7. **Domains.** Check DNS for both domains, then assign `https://auro-dae.typeb-lab.online:8080` to `registry` and `https://auro-dae-auth.typeb-lab.online:8080` to `keycloak`. Coolify generates the routes and the TLS certificates. The auth domain must be right before the first deploy, because it becomes the issuer.
8. **The deploy values in GitHub.** On the `dae` environment, add the secret `COOLIFY_API_TOKEN` and the variables `COOLIFY_WEBHOOK_URL`, `AURO_PUBLIC_URL` and `KEYCLOAK_PUBLIC_URL`. The webhook URL is `https://<coolify-host>/api/v1/deploy?uuid=<resource-uuid>&force=true`, and the last variable is the origin only, with no `/realms/auro`.
9. **First deploy.** Run the workflow from `develop` with `deploy` ticked. `migrate` runs first and then shows as exited, which is expected.
10. **The Northwind seed.** Once, after the first deploy, load the fictional demo data in the Postgres terminal. Open `psql -U postgres -d auro`, run these, paste `demo/northwind/seed.sql`, then `COMMIT;`. The issuer is `KEYCLOAK_PUBLIC_URL` plus `/realms/auro`, so seeded people match their sign-ins. A second run fails on the seed's fixed ids and changes nothing.

    ```sql
    SET auro.seed_issuer = 'https://auro-dae-auth.typeb-lab.online/realms/auro';
    SET ROLE auro_migrate;
    BEGIN;
    ```

## Adding Auro's database to the running DAE

DAE was set up before `migrate` existed. Do this once, before the first deploy that carries it. If it's skipped, that deploy fails instead of starting without migrations, because `coolify.yaml` refuses to start without `AURO_MIGRATE_DATABASE_URL`.

1. In the Postgres terminal, create the `auro` database, run the bootstrap and create the migrate login, as in step 4.
2. Add `AURO_MIGRATE_DATABASE_URL` to the `auro-dae` resource as a secret, as in step 6.
3. Deploy, as in [Releasing](#releasing).
4. Load the seed, as in step 10.

Delete this section once DAE has its database.

## Adding sign-in to the running DAE

The registry signs people in from AURO-71 on. Do this once, before the first deploy that carries it. Without `DATABASE_URL` that deploy fails, because `coolify.yaml` and the registry both refuse to start without it. Without the login, the registry starts but every sign-in fails. Neither serves an open console.

1. In the Postgres terminal, create the registry login, as in step 4.
2. Add `DATABASE_URL` to the `auro-dae` resource as a secret, as in step 6.
3. In Keycloak's admin console, make the realm match `config/keycloak/auro-realm.dae.json`, because DAE imported its realm before these settings existed (see [Keycloak's realm](#keycloaks-realm)). In realm `auro`, open the client `auro-registry`:
   - **Valid redirect URIs:** only `https://auro-dae.typeb-lab.online/auth/callback`.
   - **Valid post logout redirect URIs:** only `https://auro-dae.typeb-lab.online/`.
   - **Web origins:** none.
   - **Client scopes, `auro-registry-dedicated`, Add mapper, By configuration, User Realm Role:** name and token claim name `roles`, Multivalued on, Add to ID token on, and Add to access token, userinfo and token introspection off.
4. Deploy, as in [Releasing](#releasing).

Sign-in also needs Keycloak answering on DAE, which is AURO-2's fix. Until then `/auth/login` answers 503, and everything else that needs a session sends the browser there. Delete this section once DAE signs people in.

## Releasing

The first release that carries `migrate` needs [Adding Auro's database to the running DAE](#adding-auros-database-to-the-running-dae) done first, and the first that carries sign-in needs [Adding sign-in to the running DAE](#adding-sign-in-to-the-running-dae).

Run **Actions, Deploy, Run workflow** from the branch being deployed, or:

```bash
gh workflow run deploy.yml --ref develop -f environment=dae -f deploy=true
```

| Input | Meaning |
|---|---|
| `environment` | The GitHub environment to use. `dae` is the only choice today |
| `deploy` | Ask Coolify to redeploy after pushing. Untick it to push images only |

The branch sets the version: `develop` builds are `0.0.0-develop.<sha12>`. Each image gets three tags: `:<sha12>`, `:<version>` and `:dae`, with the moving tag pushed last. The run's SBOMs are kept for 90 days under `sbom-deploy-<sha12>`.

A CRITICAL finding that has a fix stops the run before anything is pushed. Fix it, usually by bumping a pin, and run the workflow again.

## Verifying

The workflow checks the version and the issuer itself. To check by hand:

```bash
curl -s https://auro-dae.typeb-lab.online/healthz
```

```bash
curl -s https://auro-dae-auth.typeb-lab.online/realms/auro/.well-known/openid-configuration | jq -r .issuer
```

```bash
curl -sI https://auro-dae.typeb-lab.online/
```

Expect the run's version from `/healthz`, the auth domain followed by `/realms/auro` as the issuer, and a 302 from `/` to `/auth/login?return_to=%2F`, because the console needs a session.

## Rolling back

Set `IMAGE_TAG` on the Coolify resource to an earlier immutable tag, such as a 12-character sha, and redeploy. Set it back to `dae` once a fixed build has been pushed. While it's pinned, a deploy run still pushes but fails its version check, because DAE stays on the pinned tag.

Rolling back an image doesn't roll back Keycloak's database or Auro's schema. The older build's `migrate` finds nothing to run and exits 0, and the older build runs on the newer schema. While DAE is disposable, until Sprint 2, roll the schema back by dropping the `auro` database, creating it again, running the bootstrap in it, redeploying and seeding. The login survives, because roles belong to the server, not the database. After that, it's `goose down` of the offending migration. Never step down past the decisions migration on a database with real records: its Down drops the decision log.

## Keycloak's realm

`config/keycloak/auro-realm.dae.json` is imported only when the realm doesn't exist yet. A later edit to that file doesn't reach a running DAE, and the start-up log says `Realm 'auro' already exists. Import skipped`. So a realm change takes two edits: one in the admin console, and one in the file, so a rebuilt DAE gets it too. While DAE is disposable, dropping the `keycloak` database and redeploying also works.

The file differs from the local realm in four ways only: TLS is required for external clients, it has its own display name, the client's URLs come from `AURO_PUBLIC_URL`, and the users' password comes from `KEYCLOAK_DAE_USER_PASSWORD`. Make role, client and user changes in both files.

Don't change `KEYCLOAK_PUBLIC_URL` once people have signed in. It is the issuer, and a new issuer orphans every identity under the old one.

## Values

| Value | Lives in | Secret |
|---|---|---|
| `REGISTRY_USERNAME`, `REGISTRY_PASSWORD` | GitHub repo secrets | Yes |
| `COOLIFY_API_TOKEN` | GitHub `dae` environment | Yes |
| `COOLIFY_WEBHOOK_URL`, `AURO_PUBLIC_URL`, `KEYCLOAK_PUBLIC_URL` | GitHub `dae` environment variables | No |
| Everything in `deploy/compose/coolify.env.example` | The Coolify resource | Those marked `SECRET` |

The runner never sees a runtime secret or a database credential. Only `migrate` holds `AURO_MIGRATE_DATABASE_URL`, and only `registry` holds `DATABASE_URL`.
