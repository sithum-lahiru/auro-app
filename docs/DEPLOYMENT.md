# Deployment

Nothing deploys automatically (ADR-003). A person dispatches `deploy.yml`, which builds and scans the images, pushes them, asks Coolify to pull, and passes only once the environment reports the version it built. DAE is the only environment today.

| Thing | DAE |
|---|---|
| Console and API | `https://auro-dae.typeb-lab.online`, the `registry` service on port 8080 |
| Keycloak | `https://auro-dae-auth.typeb-lab.online`, the `keycloak` service on port 8080 |
| Internal services | `connect`, `evidence` and `redact` on port 8000, with no domain |
| Model gateway | `agentgateway` on port 4000, with no domain, and placeholder provider keys until AURO-8 |
| Authorizer | `authorizer` on port 9090, plain gRPC, with no domain. It decides with the registry's rules, and shows unhealthy unless it holds rules built in the last 15 minutes |
| Migrations | `migrate`, from the registry image, runs on every deploy and exits. `registry` starts only once it has exited 0 |
| Coolify Compose resource | `auro-dae`, from `develop`, using `deploy/compose/coolify.yaml` |
| Coolify Postgres | `auro-dae-postgres`, Postgres 16, a native resource. It holds the `keycloak` and `auro` databases |
| GitHub environment | `dae` |
| Image tag | `:dae`, moved by each deploy |

All nine images are pushed. Hooks and teams-bot aren't run yet, because they exit straight away until their tickets land.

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

   Then create Auro's database, run the bootstrap in it, and create the logins the `migrate`, `registry` and `authorizer` services use, the same way. The bootstrap is `internal/db/bootstrap.sql`: open `psql` on the new database, paste the file in, then quit with `\q` before the next command. It is safe to run again. In step 6, the migrate login's password goes into `AURO_MIGRATE_DATABASE_URL`, and the registry login's into `DATABASE_URL`. The Authorizer's login reads the rules for `authorizer -cases` and, from AURO-18, for the Authorizer itself, which takes its password in `AURO_AUTHORIZER_DATABASE_URL`. Until then, keep its password in Vaultwarden only.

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

   ```bash
   psql -U postgres -c "CREATE ROLE auro_authorizer_login LOGIN IN ROLE auro_authorizer"
   ```

   ```bash
   psql -U postgres -c '\password auro_authorizer_login'
   ```

   Each other service's login comes with the ticket that gives it a database URL.

5. **The Compose resource.** Create a Docker Compose resource called `auro-dae`, pointed at this repo, `develop` and `deploy/compose/coolify.yaml`. Enable Connect To Predefined Network so Keycloak, `migrate`, the registry and the Authorizer can reach Postgres. Pick the Docker Compose build pack at the start: it can't be changed later, and a Dockerfile build pack fails on this file.
6. **Values.** Paste `deploy/compose/coolify.env.example` into the resource's environment variables, mark the secrets as secret, and replace every `change-me` value, except the gateway's six provider values: those keep their placeholders until AURO-8 (see [Adding the gateway to the running DAE](#adding-the-gateway-to-the-running-dae)). `AURO_MIGRATE_DATABASE_URL` and `DATABASE_URL` carry the two logins' passwords and the same host as `KEYCLOAK_DB_URL`. Keep a copy of each secret in Vaultwarden.
7. **Domains.** Check DNS for both domains, then assign `https://auro-dae.typeb-lab.online:8080` to `registry` and `https://auro-dae-auth.typeb-lab.online:8080` to `keycloak`. Coolify generates the routes and the TLS certificates. The auth domain must be right before the first deploy, because it becomes the issuer.
8. **The deploy values in GitHub.** On the `dae` environment, add the secret `COOLIFY_API_TOKEN` and the variables `COOLIFY_WEBHOOK_URL`, `AURO_PUBLIC_URL` and `KEYCLOAK_PUBLIC_URL`. The webhook URL is `https://<coolify-host>/api/v1/deploy?uuid=<resource-uuid>&force=true`, and the last variable is the origin only, with no `/realms/auro`.
9. **First deploy.** Run the workflow from `develop` with `deploy` ticked. `migrate` runs first and then shows as exited, which is expected.
10. **The Northwind seed.** Once, after the first deploy, load the fictional demo data in the Postgres terminal. Open `psql -U postgres -d auro`, run these, paste `demo/northwind/seed.sql`, then `COMMIT;`. The issuer is `KEYCLOAK_PUBLIC_URL` plus `/realms/auro`, so seeded people match their sign-ins. A second run fails on the seed's fixed ids and changes nothing.

    ```sql
    SET auro.seed_issuer = 'https://auro-dae-auth.typeb-lab.online/realms/auro';
    SET ROLE auro_migrate;
    BEGIN;
    ```
11. **The sample evidence pack.** Once, after the first deploy, copy the fictional sample pack into the `evidence-packs` volume, which `registry` mounts read-only. The image has no shell, so a throwaway container does the copy. The repo isn't on the host, so the file goes over by `scp` first. Coolify prefixes the volume's name with the resource's UUID, so look it up rather than assuming it.

    ```sh
    # On a laptop, from the repo root
    scp demo/northwind/evidence/northwind/privacy-act-starter-sample.pdf <coolify-host>:/tmp/

    # On the Coolify host
    VOL=$(docker volume ls -q --filter name=evidence-packs)   # such as <resource-uuid>_evidence-packs; exactly one
    docker run --rm -v "$VOL":/evidence -v /tmp/privacy-act-starter-sample.pdf:/in.pdf:ro alpine:3.20 \
      sh -c 'mkdir -p /evidence/northwind && cp /in.pdf /evidence/northwind/ && sha256sum /evidence/northwind/*.pdf'
    rm /tmp/privacy-act-starter-sample.pdf
    ```

    The printed SHA-256 is `2d0137329987dade61144009636b0e2f70ae189f6938a8656ae56610621bc436`, the seed's `evidence.pack` row. If it differs, the laptop's checkout converted the file's line endings: run `git checkout -- demo/northwind/evidence` and copy it again. The copy is mode 644, so the registry's `nonroot` user can read it. Until the file is there, a download answers 500 and the registry logs `evidence.file_failed`, and the rest of the console works.

## Adding Auro's database to the running DAE

DAE was set up before `migrate` existed. Do this once, before the first deploy that carries it. If it's skipped, that deploy fails instead of starting without migrations, because `coolify.yaml` refuses to start without `AURO_MIGRATE_DATABASE_URL`.

1. In the Postgres terminal, create the `auro` database, run the bootstrap and create the migrate login, as in step 4.
2. Add `AURO_MIGRATE_DATABASE_URL` to the `auro-dae` resource as a secret, as in step 6.
3. Deploy, as in [Releasing](#releasing).
4. Load the seed, as in step 10.

Delete this section once DAE has its database.

## Adding evidence packs to the running DAE

The console lists and downloads evidence packs from AURO-64 on. DAE was seeded before the pack's row existed, and a second run of the seed fails on its fixed ids. Do this once, after the first deploy that carries it, which creates the `evidence-packs` volume.

1. Copy the sample pack in, as in step 11.
2. In the Postgres terminal, open `psql -U postgres -d auro` and add the seed's pack row. Running it twice changes nothing.

   ```sql
   SET ROLE auro_migrate;
   INSERT INTO evidence.pack (id, pack_key, period_start, period_end, status, storage_key, sha256, created_at, finished_at)
   VALUES
     ('5eed0f00-0000-4000-8000-000000000001', 'privacy-act-starter',
      date_trunc('month', now() AT TIME ZONE 'UTC')::date,
      (date_trunc('month', now() AT TIME ZONE 'UTC') + interval '1 month' - interval '1 day')::date,
      'ready', 'northwind/privacy-act-starter-sample.pdf',
      decode('2d0137329987dade61144009636b0e2f70ae189f6938a8656ae56610621bc436', 'hex'), now(), now())
   ON CONFLICT (id) DO NOTHING;
   ```

Delete this section once DAE has the row.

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

## Adding the Authorizer's login to the running DAE

DAE was set up before the Authorizer read the registry. Do this once, before anyone runs `authorizer -cases` against DAE, and before AURO-18's deploy, which needs the login's password in `AURO_AUTHORIZER_DATABASE_URL`.

1. In the Postgres terminal, create the Authorizer's login, as in step 4.
2. Keep its password in Vaultwarden.

Delete this section once DAE has the login.

## Adding the Authorizer to the running DAE

The Authorizer serves from AURO-18 on. Do this once, before the first deploy that carries it. Without `AURO_AUTHORIZER_DATABASE_URL` that deploy fails, because `coolify.yaml` refuses to start without it. Without D-002's rules in the database, the Authorizer starts, answers every decision `unavailable` and shows unhealthy.

1. Create the Authorizer's login, as in [Adding the Authorizer's login to the running DAE](#adding-the-authorizers-login-to-the-running-dae), if DAE doesn't have it yet.
2. Add `AURO_AUTHORIZER_DATABASE_URL` to the `auro-dae` resource as a secret, as in step 6, with that login's password from Vaultwarden.
3. With Thahsan's go-ahead, because it drops everything in DAE's `auro` database: stop the `auro-dae` resource in Coolify, so no service holds a connection to it. Then, in the Postgres terminal, run `DROP DATABASE auro WITH (FORCE);`, which also ends any other session still on it, create it again and run the bootstrap in it, as in step 4. The logins survive, because roles belong to the server, not the database. DAE's seed predates D-002's rules and can't run twice, so this is how they arrive.
4. Deploy, as in [Releasing](#releasing). `migrate` runs first.
5. Load the seed, as in step 10. It brings back what the seed holds, AURO-64's and AURO-76's rows included, but nothing written since.
6. Within a minute, Coolify shows `authorizer` healthy, and its log has `authorizer.rules_loaded` with the seed's apply id.

Delete this section once DAE runs the Authorizer.

## Adding the gateway to the running DAE

agentgateway joins DAE from AURO-7 on, with no domain and placeholder provider keys. It gets real keys with AURO-8, once every call needs a token and the Authorizer's allow. Do this once, in order, before the first deploy that carries it. Without the values, that deploy fails, because `coolify.yaml` refuses to start without them.

1. Add the seven gateway values from `deploy/compose/coolify.env.example` to the `auro-dae` resource. Keep the six provider values exactly as the example has them. Generate `AGENTGATEWAY_SESSION_KEY` with `openssl rand -hex 32`, never the example's zeros, mark it secret and keep a copy in Vaultwarden.
2. Deploy, as in [Releasing](#releasing). Don't assign `agentgateway` a domain.
3. In Coolify, check that `agentgateway` is running with no restarts, and that its log has no line saying "no session key configured". Then check, on the resource's Environment Variables page, that `AGENTGATEWAY_SESSION_KEY` isn't the example's 64 zeros. The gateway starts on them without a warning, and they're published in this repo.
4. Check that nothing answers from the internet. First, on Coolify's page for `auro-dae`, check that `agentgateway` has no domain, because Coolify's proxy would serve one on 443, where the request below doesn't look. Then, from a laptop, use the server's public address from Coolify's Servers page. This must fail to connect:

   ```bash
   curl -m 5 http://<public address>:4000/v1/models
   ```

5. On the DAE host, find the gateway's container and list its networks and addresses. The first line must print exactly one name. Two mean another resource on the host has a service with the same name: stop, and find `auro-dae`'s container from Coolify's page.

   ```bash
   gw=$(docker ps --filter label=com.docker.compose.service=agentgateway --format '{{.Names}}'); echo "$gw"
   docker inspect "$gw" --format '{{range $n, $c := .NetworkSettings.Networks}}{{$n}} {{$c.IPAddress}}{{"\n"}}{{end}}'
   ```

6. From the `connect` container, resolve `agentgateway` and call both models. Its image has no `curl`, so this is Python. `agentgateway` must resolve to an address step 5 listed, `model-x` must answer 401 from OpenAI and `model-y` 500 "backend authentication failed", because both hold placeholders. If the name doesn't resolve to the gateway's own container, stop and tell Thahsan: AURO-18's and AURO-76's `authorizer:9090` would have the same problem. As in step 5, the first line must print exactly one name.

   ```bash
   cn=$(docker ps --filter label=com.docker.compose.service=connect --format '{{.Names}}'); echo "$cn"
   docker exec "$cn" python -c '
   import json, socket, urllib.error, urllib.request
   print("agentgateway resolves to", sorted({a[4][0] for a in socket.getaddrinfo("agentgateway", 4000)}))
   for model in ("model-x", "model-y"):
       body = json.dumps({"model": model, "messages": [{"role": "user", "content": "Say hello"}]}).encode()
       req = urllib.request.Request("http://agentgateway:4000/v1/chat/completions", data=body, headers={"content-type": "application/json"})
       try:
           print(model, urllib.request.urlopen(req, timeout=30).status)
       except urllib.error.HTTPError as e:
           print(model, e.code, e.read()[:120])
   '
   ```

7. Record what else reaches the gateway. For each network step 5 listed, start a throwaway container on it, from an image already on the host, and try the gateway's ports at its address on that network. Write each network and each port's result on AURO-8's ticket and TM-AZ-1, before AURO-8 puts real keys on DAE.

   ```bash
   docker run --rm --network <network> --entrypoint python registry.typeb-lab.online/auro-connect:dae -c '
   import socket
   for port in (4000, 15000, 15020, 15021):
       s = socket.socket(); s.settimeout(3)
       print(port, "open" if s.connect_ex(("<address>", port)) == 0 else "closed"); s.close()
   '
   ```

## Releasing

The first release that carries `migrate` needs [Adding Auro's database to the running DAE](#adding-auros-database-to-the-running-dae) done first, the first that carries sign-in needs [Adding sign-in to the running DAE](#adding-sign-in-to-the-running-dae), the first that carries `agentgateway` needs [Adding the gateway to the running DAE](#adding-the-gateway-to-the-running-dae), and the first that carries the Authorizer needs [Adding the Authorizer to the running DAE](#adding-the-authorizer-to-the-running-dae).

Run **Actions, Deploy, Run workflow** from the branch being deployed, or:

```bash
gh workflow run deploy.yml --ref develop -f environment=dae -f deploy=true
```

| Input | Meaning |
|---|---|
| `environment` | The GitHub environment to use. `dae` is the only choice today |
| `deploy` | Ask Coolify to redeploy after pushing. Untick it to push images only |

From AURO-8 on, a deploy recreates the Authorizer, and the gateway keeps its old address for about 10 minutes, answering 403 "authorization failed" meanwhile. So once Coolify shows `authorizer` healthy, restart the gateway on the DAE host:

```bash
gw=$(docker ps --filter label=com.docker.compose.service=agentgateway --format '{{.Names}}'); echo "$gw"
docker restart "$gw"
```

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

A tag from before AURO-7 has no `auro-agentgateway`, so a deploy pinned to one fails. To go back that far, revert AURO-7's commit on `develop` instead, deploy, and check the `agentgateway` container is gone, stopping it from Coolify's page if it's left running. If a gateway key may have been used by someone else, put the placeholders back, redeploy, and rotate that key at its provider.

A tag from before AURO-18 has an Authorizer that exits at once, and `unless-stopped` restarts it in a loop. Pin only to a tag built from AURO-18's merge on, whose Authorizer serves.

A tag from before AURO-8 has a gateway that checks no token. Before pinning one, put the six provider values back to `coolify.env.example`'s placeholders, so that gateway never holds real keys.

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

The runner never sees a runtime secret or a database credential. Only `migrate` holds `AURO_MIGRATE_DATABASE_URL`, only `registry` holds `DATABASE_URL`, only `authorizer` holds `AURO_AUTHORIZER_DATABASE_URL`, and only `agentgateway` holds the model providers' credentials.
