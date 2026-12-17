# Deployment

Nothing deploys automatically (ADR-003). A person dispatches `deploy.yml`, which builds and scans the images, pushes them, asks Coolify to pull, and passes only once the environment reports the version it built. DAE deploys from `develop`, and UAT from a frozen branch.

| Thing | DAE | UAT |
|---|---|---|
| Server | Type B's Coolify host | `auro-uat-vm` in Azure Canada Central, a second server in the same Coolify |
| Console and API | `https://auro-dae.typeb-lab.online`, the `registry` service on port 8080 | `https://auro-northwind.typeb-lab.online`, the same |
| Sign-in | Keycloak at `https://auro-dae-auth.typeb-lab.online`, the `keycloak` service on port 8080 | The demo tenant's Entra, with no secret |
| Internal services | `connect`, `evidence` and `redact` on port 8000, and `case-system` on 8090, with no domain | The same |
| Model gateway | `agentgateway` on port 4000, with no domain, and placeholder provider keys until AURO-8 | `agentgateway` on ports 4000 and 4002, checking the demo tenant's tokens, and reaching Azure OpenAI as the VM's `auro-uat-gateway` identity, with no secret (AURO-122). Model C reaches Anthropic with Northwind's key (ADR-036, AURO-210). Only `/mcp` is published, on `auro-northwind-gateway.typeb-lab.online`, to port 4002 with the path kept |
| Authorizer | `authorizer` on port 9090, plain gRPC, with no domain. It decides with the registry's rules, and shows unhealthy unless it holds rules built in the last 15 minutes | The same |
| Teams bot | `https://auro-dae-bot.typeb-lab.online`, the `teams-bot` service on port 3978. Its port 8080 is for the registry, with no domain | `https://auro-northwind-bot.typeb-lab.online`, the same |
| Migrations | `migrate`, from the registry image, runs on every deploy and exits. `registry` starts only once it has exited 0 | The same |
| Coolify Compose resource | `auro-dae`, from `develop`, using `deploy/compose/coolify.yaml` | `auro-uat`, from the frozen branch being deployed, using `deploy/compose/coolify.uat.yaml` |
| Coolify Postgres | `auro-dae-postgres`, Postgres 16, a native resource. It holds the `keycloak` and `auro` databases | `auro-uat-postgres`, the same with no backups. It holds only `auro` |
| GitHub environment | `dae` | `uat`, for frozen branches only, with the tech lead's approval |
| Image tag | `:dae`, moved by each deploy | `:uat`, moved by each UAT deploy |

All ten images are pushed. Hooks isn't run yet, because it exits straight away until its ticket lands. UAT runs eight of them, the case system, the Teams bot and the gateway among them: no Keycloak, and no hooks.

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

5. **The Compose resource.** Create a Docker Compose resource called `auro-dae`, pointed at this repo, `develop` and `deploy/compose/coolify.yaml`. On the Advanced tab, under Build & deploy, then Docker compose, set Predefined network to "Connect to predefined network", so Keycloak, `migrate`, the registry and the Authorizer can reach Postgres. A new resource starts without it. Pick the Docker Compose build pack at the start: it can't be changed later, and a Dockerfile build pack fails on this file.
6. **Values.** Paste `deploy/compose/coolify.env.example` into the resource's environment variables, mark the secrets as secret, and replace every `change-me` value, except the gateway's six provider values: those keep their placeholders until AURO-8 (see [Adding the gateway to the running DAE](#adding-the-gateway-to-the-running-dae)). `AURO_MIGRATE_DATABASE_URL` and `DATABASE_URL` carry the two logins' passwords and the same host as `KEYCLOAK_DB_URL`. Keep a copy of each secret in Vaultwarden.
7. **Domains.** Check DNS for both domains, then in the resource's Domains, add one for `registry` and one for `keycloak`, each with protocol `https`, the domain with no `https://`, and port `8080`: `auro-dae.typeb-lab.online` for `registry` and `auro-dae-auth.typeb-lab.online` for `keycloak`. Coolify also saves a `www.` twin of each, a name that doesn't resolve, so delete those two rows. Deleting a row removes only its own name. Coolify generates the routes and the TLS certificates. The auth domain must be right before the first deploy, because it becomes the issuer.
8. **The deploy values in GitHub.** On the `dae` environment, add the secret `COOLIFY_API_TOKEN` and the variables `COOLIFY_WEBHOOK_URL`, `AURO_PUBLIC_URL` and `ISSUER_URL`. The webhook URL is `https://<coolify-host>/api/v1/deploy?uuid=<resource-uuid>&force=true`, and `ISSUER_URL` is the whole issuer, `https://auro-dae-auth.typeb-lab.online/realms/auro`.
9. **First deploy.** Run the workflow from `develop` with `deploy` ticked. `migrate` runs first and then shows as exited, which is expected.
10. **The Northwind seed.** Once, after the first deploy, load the fictional demo data in the Postgres terminal. Open `psql -U postgres -d auro`, run these, paste `demo/northwind/seed.sql`, then `COMMIT;`. The issuer is `KEYCLOAK_PUBLIC_URL` plus `/realms/auro`, so seeded people match their sign-ins. A second run fails on the seed's fixed ids and changes nothing. The three `auro.seed_microsoft_*` values link Northwind's people and labels to the demo tenant, for Connect (AURO-76). Leave them out and the seed adds no Microsoft identity or label mapping. Type them in the terminal, never into a file in the repo.

    ```sql
    SET auro.seed_issuer = 'https://auro-dae-auth.typeb-lab.online/realms/auro';
    SET auro.seed_microsoft_tenant = '<tenant id>';
    SET auro.seed_microsoft_labels = '<label id>=pii,<label id>=internal';
    SET auro.seed_microsoft_people = 'maya.chen=<object id>,jordan.blake=<object id>';
    SET ROLE auro_migrate;
    BEGIN;
    ```
11. **The evidence pack.** After the first deploy, and again whenever the pack's file changes, copy Northwind's fictional evidence pack into the `evidence-packs` volume, which `registry` mounts read-only. The image has no shell, so a throwaway container does the copy. The repo isn't on the host, so the file goes over by `scp` first. Coolify prefixes the volume's name with the resource's UUID, so look it up rather than assuming it.

    ```sh
    # On a laptop, from the repo root
    scp demo/northwind/evidence/northwind/policy-evidence-pack-2.pdf <coolify-host>:/tmp/

    # On the Coolify host
    VOL=$(docker volume ls -q --filter name=evidence-packs)   # such as <resource-uuid>_evidence-packs; exactly one
    docker run --rm -v "$VOL":/evidence -v /tmp/policy-evidence-pack-2.pdf:/in.pdf:ro alpine:3.20 \
      sh -c 'mkdir -p /evidence/northwind && cp /in.pdf /evidence/northwind/policy-evidence-pack-2.pdf && sha256sum /evidence/northwind/*.pdf'
    rm /tmp/policy-evidence-pack-2.pdf
    ```


    After deploying the first build with AURO-146 to a database seeded before it, upgrade its packs to `0.2.0`: open `psql -U postgres -d auro` in the Postgres resource's terminal, paste in `demo/northwind/upgrade-0.2.0.sql`, which sets its own role to `auro_migrate`, then quit with `\q`. It refuses, changing nothing, unless the rows are the old seed's, so a second run is harmless. Within 5 minutes the Authorizer's `authorizer.policy_loaded` log names `privacy-act-starter`, `approved-models` and `northwind-access` at `0.2.0`, with 4, 2 and 13 rules. A reset skips this, because the new seed is already at `0.2.0`. `demo/northwind/downgrade-0.1.0.sql` reverses it for a rollback.
    The file must be `northwind/policy-evidence-pack-2.pdf`, the seed's `storage_key`. AURO-185 rebuilt the pack under this new name, as AURO-146 and AURO-158 did with theirs, so a volume holding only an older name needs this copy before the next reset, or a download answers 500. Leave the older files there: an earlier build's seed still names them, so a rollback finds its own. The printed SHA-256 is `512a304cdb68b0f35617ae084d8ada295134a5e5b2f68a10835371a99b6b3a19`, the seed's `evidence.pack` row. If it differs, the laptop's checkout converted the file's line endings: run `git checkout -- demo/northwind/evidence` and copy it again. The copy is mode 644, so the registry's `nonroot` user can read it. Until the file is there, a download answers 500 and the registry logs `evidence.file_failed`, and the rest of the console works.

## UAT's first-time setup

UAT is a second server in the same Coolify: an Azure VM in Canada Central, with Entra instead of Keycloak (AURO-62). AURO-123 runs these first, once the Auro UAT subscription exists. Do these in order. Step 7 on waits for the tech lead to cut the first frozen branch. No tenant ID, client ID or object ID goes in the repo: they live in Coolify, the `uat` GitHub environment and Azure.

1. **Azure.** Apply `deploy/tofu/uat` as [deploy/tofu/README.md](../deploy/tofu/README.md) says, with the Coolify host's real outbound IP in `ssh_sources`, from `curl -4 -s https://ifconfig.me` on that host and not from DNS, which can point at Cloudflare. Coolify's public key goes in `coolify_ssh_public_key`, and `ssh_public_keys` holds only the admins' keys, for `auro`. Then run the Azure checks in [WALKTHROUGH.md](../demo/northwind/WALKTHROUGH.md).
2. **Entra.** Set up the console app for UAT, as [deploy/entra/README.md](../deploy/entra/README.md) says.
3. **The server.** In Coolify, add a server with the VM's IP (`tofu output public_ip`), port 22, the user `coolify` and UAT's Coolify key, then validate it, which installs Docker. Coolify needs root or a user with sudo and no password. cloud-init gives `coolify` that, with only the key in `coolify_ssh_public_key`, and named admins sign in as `auro`.
4. **Registry login on the VM.** Run `sudo docker login registry.typeb-lab.online` on the VM, with the registry credentials from Vaultwarden. Coolify needs the login in two places. Its own `docker` commands run through sudo as `coolify`, so they read root's login. But it pulls the images inside a helper container, which reads the login from the home of the user it connects as, `coolify`. So copy root's login to `coolify`, readable only by it:

   ```bash
   sudo install -d -o coolify -g coolify -m 700 /home/coolify/.docker
   sudo install -o coolify -g coolify -m 600 /root/.docker/config.json /home/coolify/.docker/config.json
   ```

   Check: `sudo docker pull registry.typeb-lab.online/auro-registry:dae` works, and `sudo test -s /home/coolify/.docker/config.json && echo ok` prints `ok`. The pull uses root's login, so only the second proves the copy. Coolify mounts the file only when it exists, so without the copy a deploy fails with "pull access denied" on the first image it pulls. A later `docker login`, such as after the registry's password changes, needs the copy again.

5. **Postgres.** Create a PostgreSQL 16 resource called `auro-uat-postgres` on the UAT server, with no backups, because UAT holds nothing worth keeping (ADR-010). In its terminal, create the `auro` database, run the bootstrap and create the three logins, for `migrate`, the registry and the Authorizer, as in step 4, with nothing for Keycloak. Then mark the server as UAT's. The reset checks this mark before it touches anything, and it's on the `postgres` database, which the reset never drops:

   ```bash
   psql -U postgres -c "ALTER DATABASE postgres SET auro.environment = 'uat'"
   ```

   Check: `psql -U postgres -Atc "SHOW auro.environment"` prints `uat`.

6. **The `uat` GitHub environment.** In the repo's Settings, Environments, create `uat`. Under Deployment branches and tags, allow only the branches `release-*` and `hotfix-*`, add the tech lead as a required reviewer, and add the secret `COOLIFY_API_TOKEN`, as on `dae`. Do this before any run names `uat`, because GitHub creates a missing environment on its first use, with no protection.
7. **Make the images exist.** Run the workflow from the frozen branch with `environment` set to `uat` and `deploy` unticked, as in [Releasing to UAT](#releasing-to-uat), so the `:uat` tag exists before the resource does. It waits for the tech lead's approval.
8. **The Compose resource.** On the UAT server, create a Docker Compose resource called `auro-uat`, from the GitHub App source, pointed at this repo, the frozen branch and `deploy/compose/coolify.uat.yaml`, with the Docker Compose build pack. Using the GitHub App source needs the tech lead's Coolify role. Leave Auto Deploy on Manual deployments only. `migrate` and the registry reach Postgres through Coolify's predefined network, which a new resource starts without. On the Advanced tab, under Build & deploy, then Docker compose, set Predefined network to "Connect to predefined network". Check: Show Deployable Compose lists the `coolify` network under every service. If Coolify read another Compose file before this one, it keeps an empty variable for each of that file's values, so delete those and keep only the ones `coolify.uat.yaml` reads.
9. **Values.** Paste `deploy/compose/coolify.uat.env.example` into the resource's environment variables, mark `AURO_MIGRATE_DATABASE_URL`, `DATABASE_URL`, `AURO_AUTHORIZER_DATABASE_URL`, `AGENTGATEWAY_SESSION_KEY` and `ANTHROPIC_API_KEY` as secret, and replace every placeholder but `OPENAI_API_KEY`'s, which keeps its own, because UAT calls no OpenAI model (ADR-020). Keep a copy of each secret in Vaultwarden.

   | Value | Set it to |
   |---|---|
   | `IMAGE_TAG` | `uat` |
   | `AURO_PUBLIC_URL` | `https://auro-northwind.typeb-lab.online` |
   | `ENTRA_TENANT_ID` | The demo tenant's ID |
   | `ENTRA_CONSOLE_CLIENT_ID` | The Auro console app's client ID |
   | `AURO_CONSOLE_IDENTITY_CLIENT_ID` | `tofu output -raw console_identity_client_id` |
   | `AURO_MIGRATE_DATABASE_URL`, `DATABASE_URL`, `AURO_AUTHORIZER_DATABASE_URL` | The three logins' URLs, with the host from the internal URL Coolify shows on `auro-uat-postgres` |
   | `ENTRA_GATEWAY_CLIENT_ID` | The Auro gateway app's client ID ([deploy/entra/README.md](../deploy/entra/README.md#auro-gateway)) |
   | `AZURE_OPENAI_RESOURCE` | The OpenAI account's name, `<name_prefix>-openai` in `deploy/tofu/uat`, so `auro-uat-openai` |
   | `AZURE_TENANT_ID` | The demo tenant's ID, as `ENTRA_TENANT_ID` |
   | `AZURE_CLIENT_ID` | `tofu output -raw gateway_identity_client_id`. There's no `AZURE_CLIENT_SECRET`, so the gateway reaches Azure as this managed identity |
   | `OPENAI_API_KEY` | The example's placeholder |
   | `ANTHROPIC_API_KEY` | Northwind's Anthropic key, from Vaultwarden, for Model C (ADR-036, AURO-210). Never in the repo, a ticket or a log |
   | `AGENTGATEWAY_SESSION_KEY` | `openssl rand -hex 32` |

10. **Domain.** Send the tech lead the VM's IP (`tofu output -raw public_ip`) for `auro-northwind.typeb-lab.online`'s record, as in [UAT's public addresses](#uats-public-addresses). Check it resolves, then in the resource's Domains, add one for `registry`: protocol `https`, domain `auro-northwind.typeb-lab.online` with no `https://`, and port `8080`. Coolify also saves `www.auro-northwind.typeb-lab.online`, a name that doesn't resolve, so delete that row. Deleting a row removes only its own name. On the console app in Entra, add `https://auro-northwind.typeb-lab.online/auth/callback` as a Web redirect URI. The domain must be right before the first deploy, because it's the redirect URI.
11. **The deploy values in GitHub.** Now that `auro-uat` and its domain exist, add these variables to the `uat` environment:

    | Variable | Value |
    |---|---|
    | `COOLIFY_WEBHOOK_URL` | `https://<coolify-host>/api/v1/deploy?uuid=<auro-uat-uuid>&force=true` |
    | `AURO_PUBLIC_URL` | `https://auro-northwind.typeb-lab.online` |
    | `ISSUER_URL` | `https://login.microsoftonline.com/<tenant>/v2.0`, with the demo tenant's ID |

12. **First deploy.** Run the workflow from the frozen branch with `deploy` ticked. It waits for the tech lead's approval, then for UAT to report the branch's version and Entra to answer as `ISSUER_URL`. `authorizer` shows unhealthy until the first reset seeds its rules, so after step 13, [reset UAT](#resetting-uat).
13. **The evidence pack.** From AURO-64 on, copy Northwind's fictional evidence pack into the `evidence-packs` volume, which `registry` mounts read-only, as DAE's setup does. A new volume starts empty, and until the file is there, a download answers 500 and the registry logs `evidence.file_failed`. That fails the walkthrough's steps 15 and 16, and the check after a reset. A reset keeps the volume, so this runs once per VM, again whenever the pack's file changes, before the reset that seeds its row, and again if a key change replaces the VM ([deploy/tofu/README.md](../deploy/tofu/README.md)). The registry's image has no shell, so a throwaway container does the copy, and Coolify prefixes the volume's name with the resource's UUID, so look it up.

    ```sh
    # On a laptop, from the repo root
    scp demo/northwind/evidence/northwind/policy-evidence-pack-2.pdf auro@<vm-ip>:/tmp/

    # On the VM, as auro
    VOL=$(sudo docker volume ls -q --filter name=evidence-packs)   # such as <resource-uuid>_evidence-packs; exactly one
    sudo docker run --rm -v "$VOL":/evidence -v /tmp/policy-evidence-pack-2.pdf:/in.pdf:ro alpine:3.20 \
      sh -c 'mkdir -p /evidence/northwind && cp /in.pdf /evidence/northwind/policy-evidence-pack-2.pdf && sha256sum /evidence/northwind/*.pdf'
    rm /tmp/policy-evidence-pack-2.pdf
    ```


    After deploying the first build with AURO-146 to a database seeded before it, upgrade its packs to `0.2.0`: open `psql -U postgres -d auro` in the Postgres resource's terminal, paste in `demo/northwind/upgrade-0.2.0.sql`, which sets its own role to `auro_migrate`, then quit with `\q`. It refuses, changing nothing, unless the rows are the old seed's, so a second run is harmless. Within 5 minutes the Authorizer's `authorizer.policy_loaded` log names `privacy-act-starter`, `approved-models` and `northwind-access` at `0.2.0`, with 4, 2 and 13 rules. A reset skips this, because the new seed is already at `0.2.0`. `demo/northwind/downgrade-0.1.0.sql` reverses it for a rollback.
    The printed SHA-256 must be the `sha256` of the seed's `evidence.pack` row for `privacy-act-starter`, `512a304cdb68b0f35617ae084d8ada295134a5e5b2f68a10835371a99b6b3a19`. AURO-185 rebuilt the file as `policy-evidence-pack-2.pdf`, as AURO-146 and AURO-158 renamed theirs, so the first release carrying AURO-185 needs this copy before its first reset. Leave the older files in the volume, so a rollback to an earlier build still finds its own. If it differs, the laptop's checkout converted the file's line endings: run `git checkout -- demo/northwind/evidence` and copy it again.

## Starting and stopping UAT

The Auro UAT subscription is billed by the hour, so `auro-uat-vm` runs only while UAT is in use, and is deallocated between sessions. A deploy, a reset or a walkthrough step needs it running, so ask the tech lead first. It stays running from Thu 26 Nov through the acceptance run on Fri 27 Nov, and from the last rehearsal, the recorded one on Mon 30 Nov, through the demo on Tue 1 Dec, because a start that fails for capacity, as step 1 warns, can't be risked on the demo's morning.

1. **Start it**, an hour ahead of a dated session, because a start fails if Azure has no capacity for its size that hour:

   ```bash
   az vm start -g auro-uat-rg -n auro-uat-vm
   ```

2. **Validate the server in Coolify.** Coolify's checks failed while the VM was off, so it shows the server as unreachable, and may have emailed about it. Validate it before a deploy.
3. **Deallocate it** when the session ends:

   ```bash
   az vm deallocate -g auro-uat-rg -n auro-uat-vm
   ```

   Check: `az vm get-instance-view -g auro-uat-rg -n auro-uat-vm --query "instanceView.statuses[?starts_with(code,'PowerState')].displayStatus | [0]" -o tsv` prints `VM deallocated`. `az vm stop` isn't enough, because a stopped VM still bills for compute, and `tofu destroy` takes Postgres and Coolify's setup with the disk.

The public IP is static, so Coolify's server, the DNS records and `ssh_sources` stay the same, and Postgres keeps its data on the disk. The disk and the IP still bill while the VM is deallocated. If SSH times out once it's running, your own IP may have changed, as [deploy/tofu/README.md](../deploy/tofu/README.md) says.

## Adding Auro's database to the running DAE

DAE was set up before `migrate` existed. Do this once, before the first deploy that carries it. If it's skipped, that deploy fails instead of starting without migrations, because `coolify.yaml` refuses to start without `AURO_MIGRATE_DATABASE_URL`.

1. In the Postgres terminal, create the `auro` database, run the bootstrap and create the migrate login, as in step 4.
2. Add `AURO_MIGRATE_DATABASE_URL` to the `auro-dae` resource as a secret, as in step 6.
3. Deploy, as in [Releasing](#releasing).
4. Load the seed, as in step 10.

Delete this section once DAE has its database.

## Adding evidence packs to the running DAE

The console lists and downloads evidence packs from AURO-64 on. DAE was seeded before the pack's row existed, and a second run of the seed fails on its fixed ids. Do this once, after the first deploy that carries it, which creates the `evidence-packs` volume.

A running DAE keeps AURO-146's pack, `northwind/policy-evidence-pack.pdf`, until its database is rebuilt. DAE loaded the seed once, so its log doesn't hold the rows behind AURO-185's `policy-evidence-pack-2.pdf`, and that file's figures wouldn't match its `/decisions`. A rebuilt DAE loads the current seed, so step 11's copy is the one it needs.

1. Copy AURO-146's pack in, as in step 11, with its file and name in place of `policy-evidence-pack-2.pdf`. The checkout no longer holds it, so take it from `develop`'s history first, in Git Bash, from the repo root: `git show ec1f3fc:demo/northwind/evidence/northwind/policy-evidence-pack.pdf > policy-evidence-pack.pdf`. Its printed SHA-256 is `5cb51db2d46e5e34d18e6e9abc65cf570720a941d1803acb2970481f3669d7d6`.
2. In the Postgres terminal, open `psql -U postgres -d auro` and add the seed's pack row. Running it twice changes nothing.

   ```sql
   SET ROLE auro_migrate;
   INSERT INTO evidence.pack (id, pack_key, period_start, period_end, status, storage_key, sha256, created_at, finished_at)
   VALUES
     ('5eed0f00-0000-4000-8000-000000000001', 'privacy-act-starter',
      date_trunc('month', now() AT TIME ZONE 'UTC')::date,
      (date_trunc('month', now() AT TIME ZONE 'UTC') + interval '1 month' - interval '1 day')::date,
      'ready', 'northwind/policy-evidence-pack.pdf',
      decode('5cb51db2d46e5e34d18e6e9abc65cf570720a941d1803acb2970481f3669d7d6', 'hex'), now(), now())
   ON CONFLICT (id) DO NOTHING;
   ```

3. A row added before AURO-146 still names an older file. Once step 1 has copied the new file in, point the row at it. Running it twice changes nothing.

   ```sql
   SET ROLE auro_migrate;
   UPDATE evidence.pack
   SET storage_key = 'northwind/policy-evidence-pack.pdf',
       sha256 = decode('5cb51db2d46e5e34d18e6e9abc65cf570720a941d1803acb2970481f3669d7d6', 'hex')
   WHERE id = '5eed0f00-0000-4000-8000-000000000001';
   ```

   To roll back, set them back to `northwind/privacy-act-starter.pdf` and `1b6c8aabbdcbd89368af5b82bb4a72464ac3ee3aeaa8579be1b522ae23a701dc`, or before AURO-158, to `northwind/privacy-act-starter-sample.pdf` and `2d0137329987dade61144009636b0e2f70ae189f6938a8656ae56610621bc436`.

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

## The MCP route on DAE

AURO-114's MCP listener is in `config/agentgateway/config.yaml`, which `auro-agentgateway` bakes in. So the first deploy that carries it brings it, with nothing to set. It listens on 4002 on the Compose network only, because `coolify.yaml` publishes no port and `agentgateway` has no domain. Run these after that deploy.

1. From a laptop, with the server's public address from Coolify's Servers page, this must fail to connect:

   ```bash
   curl -m 5 http://<public address>:4002/mcp
   ```

2. Check DAE's database has the case system's tools. They and their rules exist only in `demo/northwind/seed.sql`, since AURO-107, and DAE's seed can't run twice. In the Postgres terminal, open `psql -U postgres -d auro` and run `SELECT count(*) FROM registry.tool WHERE connector = 'case-system';`. It must print 3. If it prints 0, rebuild DAE's `auro` database and load the seed again. Do this only with Thahsan's go-ahead, because it drops every decision, approval and other row written since the seed:
   1. Stop the `auro-dae` resource in Coolify, so no service holds a connection to the database.
   2. In the Postgres terminal, run `DROP DATABASE auro WITH (FORCE);`, then create it again and run the bootstrap in it, as in step 4 of [First-time setup](#first-time-setup). The logins survive, because roles belong to the server, not the database.
   3. Deploy, as in [Releasing](#releasing). `migrate` runs first.
   4. Load the seed, as in step 10 of [First-time setup](#first-time-setup), then run the count again.
3. From the `connect` container, get the intake agent's token and call the MCP listener: `initialize` without the token, then `initialize` and `tools/list` with it. The secret is `KEYCLOAK_INTAKE_AGENT_SECRET` from Vaultwarden, read without echo and passed on standard input. As in [Adding the gateway to the running DAE](#adding-the-gateway-to-the-running-dae), the first line must print exactly one name.

   ```bash
   cn=$(docker ps --filter label=com.docker.compose.service=connect --format '{{.Names}}'); echo "$cn"
   read -rs KEYCLOAK_INTAKE_AGENT_SECRET
   printf %s "$KEYCLOAK_INTAKE_AGENT_SECRET" | docker exec -i "$cn" python -c '
   import json, sys, urllib.error, urllib.parse, urllib.request
   form = urllib.parse.urlencode({"grant_type": "client_credentials", "client_id": "intake-agent", "client_secret": sys.stdin.read()}).encode()
   token = json.load(urllib.request.urlopen("http://keycloak:8080/realms/auro/protocol/openid-connect/token", data=form, timeout=30))["access_token"]
   init = {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "dae-check", "version": "0"}}
   for method, params, auth in (("initialize", init, False), ("initialize", init, True), ("tools/list", {}, True)):
       headers = {"content-type": "application/json", "accept": "application/json, text/event-stream", "mcp-protocol-version": "2025-06-18"}
       if auth:
           headers["authorization"] = "Bearer " + token
       body = json.dumps({"jsonrpc": "2.0", "id": 1, "method": method, "params": params}).encode()
       req = urllib.request.Request("http://agentgateway:4002/mcp", data=body, headers=headers)
       try:
           r = urllib.request.urlopen(req, timeout=30)
           status, text = r.status, r.read().decode()
       except urllib.error.HTTPError as e:
           status, text = e.code, e.read().decode()
       data = [line[5:].strip() for line in text.splitlines() if line.startswith("data:")]
       print(method, "token" if auth else "no token", status, (data[-1] if data else text)[:200])
   '
   unset KEYCLOAK_INTAKE_AGENT_SECRET
   ```

   Without the token, `initialize` gets 401. With it, `initialize` returns the case system's `serverInfo`, and `tools/list` the three tools, `search_cases`, `update_case` and `send_case_file`. Before AURO-117's `case-system` is on DAE, both are 500 with error `-32603` "failed to send message", which still shows the request got past the check to the route. A 404 means the deploy didn't carry the listener. A 200 with an empty list means the database is missing the tools, so go back to step 2. The route isn't at fault.

4. Add 4002 to the ports that [Adding the gateway to the running DAE](#adding-the-gateway-to-the-running-dae)'s step 7 tries, and write what each network reaches on AURO-114's ticket and TM-AZ-1.

## Connect on DAE

Connect (AURO-76) is deployed but off. With `CONNECT_CONFIG` empty it serves `/healthz` and reads nothing. So all nine Connect values in `coolify.env.example` are empty, and a deploy works without them. Its config file is mounted at `/etc/auro/connect.toml`, from the text in `CONNECT_CONFIG_TOML` (AURO-126). Without that text the file is one comment line, and Connect reads it only once `CONNECT_CONFIG` names it.

To turn it on, in this order. UAT takes the same steps on its own resource, with its own certificate and values:

1. **The certificate.** Make DAE its own certificate, never the laptop's, and upload its public half to Connect's app ([Entra apps](../deploy/entra/README.md#auro-connect)). Its private key must be unencrypted, so pass `-noenc` to `openssl req`: Connect refuses an encrypted one. The PEM, with its private key, goes in `CONNECT_CERTIFICATE` as a locked, multiline secret variable (ADR-006), and never as a file on the host.
2. **The other values.** Set the registry's two, with `AURO_AUTHORIZER_ADDR` as `authorizer:9090`. Then set `AURO_API_TOKEN`, `ENTRA_TENANT_ID`, `CONNECT_CLIENT_ID` and `CONNECT_REF_KEY`, as [Connect's README](../python/connect/README.md#read-the-demo-tenant-from-a-laptop) makes them.
3. **The config file's text.** It names the tenant's sites, so it isn't in the repo or the image. Start from `config/connect/connect.example.toml`, and name every secret as `${NAME}`, with `pem = "${CONNECT_CERTIFICATE}"` in place of `path`. On the resource's Environment Variables page, add `CONNECT_CONFIG_TOML` by hand: Coolify doesn't list a variable that only a top-level `configs` uses. Make it Literal and multiline, and lock it. Its first value is step 4's canary, never the real text. The text must hold no `'`, not even in a comment or a TOML literal string: Coolify single-quotes each value in its env file, Compose can't read one inside, and the deploy fails at Coolify's build step. The example has none, and `scripts/check-connect-config.sh` keeps it that way.
4. **Check the names arrive as written, with a canary first.** Leave `CONNECT_CONFIG` empty. Set `CONNECT_CONFIG_TOML` to only these two lines, which name no secret, and redeploy:

   ```
   # AURO-126 canary
   # ${IMAGE_TAG}
   ```

   In Coolify's terminal for `connect`, run these. They print counts, never the file:

   ```bash
   grep -c '' /etc/auro/connect.toml
   grep -c -F '${IMAGE_TAG}' /etc/auro/connect.toml
   ```

   They must print `2` and `1`. A first `1` means Coolify lost the newline, so stop. A second `0` means Coolify wrote the value in double quotes and filled the name in, as it would every name in the real text. Then write each `${` as `$${`, in the canary and later in the text, redeploy, and check again. Use that form only then: where Coolify keeps the value as written, `$${` reaches Connect as it is, and Connect refuses it. Once the canary passes, replace it with the real text, redeploy, and check again:

   ```bash
   grep -c -F 'pem = "${CONNECT_CERTIFICATE}"' /etc/auro/connect.toml
   grep -c -F -- '-----BEGIN' /etc/auro/connect.toml
   ```

   The first must print `1` and the second `0`, so the certificate's name is there and no key is.
5. **`CONNECT_CONFIG`.** Set it to `/etc/auro/connect.toml`, and redeploy. Each source runs at once, and every run logs one `connect.run` line whatever happens to it, so check the outcome, not just the line. In Coolify's logs for `connect`, a line with `"kind": "interaction_export"` must have `"outcome": "ok"` within 5 minutes. The first runs can show `auro_unavailable` when Connect starts before the registry is up. `interaction_export` runs again within 5 minutes, but `labels` and `audit` wait an hour and 15 minutes, so restart `connect` alone to run them again at once. `microsoft_unauthorized` means Entra refused the certificate, and `auro_unauthorized` that the registry refused the token. [Is a source stopped?](../python/connect/README.md#is-a-source-stopped) lists the rest. The line holds counts, ids and a code only, so it's safe to read.

## Adding ISSUER_URL to the running DAE

From AURO-62 on, `deploy.yml` checks the issuer from the GitHub variable `ISSUER_URL`, not `KEYCLOAK_PUBLIC_URL`. Do this once, before the first DAE deploy that carries it. If it's skipped, that deploy fails at its values check, naming `ISSUER_URL`, before any image is built.

1. On the `dae` GitHub environment, add the variable `ISSUER_URL` as `https://auro-dae-auth.typeb-lab.online/realms/auro`.
2. Deploy, as in [Releasing](#releasing).
3. Once it passes, delete the `KEYCLOAK_PUBLIC_URL` variable from the `dae` environment. The Coolify value of the same name stays, because Keycloak and the registry read it.

Delete this section once DAE has deployed with it.

## Adding the device grant to the running DAE

From AURO-20 on, the `intake-agent` client can use the OAuth 2.0 Device Authorization Grant, so a person can sign in to the intake agent and it acts for them (ADR-035). `config/keycloak/auro-realm.dae.json` has the grant, but DAE imported its realm before that (see [Keycloak's realm](#keycloaks-realm)), so it's turned on by hand. Whoever holds DAE's Keycloak admin login does this once. Nothing else changes, and the intake agent acting alone works the same before and after.

1. In Keycloak's admin console, in realm `auro`, open **Clients**, `intake-agent`, **Settings**. Under **Capability config**, turn on **OAuth 2.0 Device Authorization Grant**, leave everything else as it is, and **Save**.
2. From a laptop, ask DAE's device endpoint for a code as `intake-agent`. The secret is `KEYCLOAK_INTAKE_AGENT_SECRET` from Vaultwarden, read without echo and passed on standard input. The last line must print `user code: yes`. "Invalid client credentials" means the secret is wrong, and any other `unauthorized_client` means step 1 didn't save. Nobody signs in, and the code expires unused after 10 minutes.

   ```bash
   read -rs KEYCLOAK_INTAKE_AGENT_SECRET
   printf %s "$KEYCLOAK_INTAKE_AGENT_SECRET" | curl -sS -X POST https://auro-dae-auth.typeb-lab.online/realms/auro/protocol/openid-connect/auth/device \
     --data-urlencode client_id=intake-agent --data-urlencode client_secret@- \
     | jq -r 'if .user_code then "user code: yes" else "refused: \(.error), \(.error_description)" end'
   unset KEYCLOAK_INTAKE_AGENT_SECRET
   ```

Delete this section once DAE has the grant.

## Releasing

The first release that carries `migrate` needs [Adding Auro's database to the running DAE](#adding-auros-database-to-the-running-dae) done first, the first that carries sign-in needs [Adding sign-in to the running DAE](#adding-sign-in-to-the-running-dae), the first that carries `agentgateway` needs [Adding the gateway to the running DAE](#adding-the-gateway-to-the-running-dae), the first that carries the Authorizer needs [Adding the Authorizer to the running DAE](#adding-the-authorizer-to-the-running-dae), and the first that reads `ISSUER_URL` needs [Adding ISSUER_URL to the running DAE](#adding-issuer_url-to-the-running-dae).

Run **Actions, Deploy, Run workflow** from the branch being deployed, or:

```bash
gh workflow run deploy.yml --ref develop -f environment=dae -f deploy=true
```

| Input | Meaning |
|---|---|
| `environment` | The GitHub environment to use: `dae` from `develop`, or `uat` from a frozen branch |
| `deploy` | Ask Coolify to redeploy after pushing. Untick it to push images only |

From AURO-8 on, a deploy recreates the Authorizer, and the gateway keeps its old address for about 10 minutes, answering 403 "authorization failed" meanwhile. So once Coolify shows `authorizer` healthy, restart the gateway on the DAE host:

```bash
gw=$(docker ps --filter label=com.docker.compose.service=agentgateway --format '{{.Names}}'); echo "$gw"
docker restart "$gw"
```

The branch sets the version: `develop` builds are `0.0.0-develop.<sha12>`, and a `release-X.Y.Z` or `hotfix-X.Y.Z` branch's are `X.Y.Z`. Each image gets three tags: `:<sha12>`, `:<version>` and the environment's, `:dae` or `:uat`, with the moving tag pushed last. The run's SBOMs are kept for 90 days under `sbom-deploy-<sha12>`.

A CRITICAL finding that has a fix stops the run before anything is pushed. Fix it, usually by bumping a pin, and run the workflow again.

### Releasing to UAT

Only the tech lead releases to UAT, from a frozen branch:

```bash
gh workflow run deploy.yml --ref release-X.Y.Z -f environment=uat -f deploy=true
```

The run waits for the tech lead's approval on the `uat` environment, and `deploy-meta.sh` refuses any branch that isn't `release-X.Y.Z` or `hotfix-X.Y.Z`.

Coolify reads `coolify.uat.yaml` from the resource's own branch, not the run's. So before the first UAT deploy from a new frozen branch, set the `auro-uat` resource's branch to it in Coolify, and check its compose file is still `deploy/compose/coolify.uat.yaml`. If that's skipped, the deploy still passes, because the images carry the version, but UAT runs the old branch's compose file.

The first UAT release that carries `agentgateway` needs its seven values, from step 9 of [UAT's first-time setup](#uats-first-time-setup), on `auro-uat` before it deploys, or the deploy fails on the first one missing. Its domain comes once that release runs ([UAT's public addresses](#uats-public-addresses)).

The first UAT release that carries Model C (AURO-210) needs `ANTHROPIC_API_KEY` on `auro-uat` set to Northwind's Anthropic key from Vaultwarden, marked secret, before it deploys. The placeholder still deploys, but Model C's calls then get Anthropic's refusal. Model C's registry rows come from the seed, so its first reset afterwards brings it in, and that reset's counts are the new step 16 baseline in [WALKTHROUGH.md](../demo/northwind/WALKTHROUGH.md).

A UAT release recreates the Authorizer too, so the gateway keeps its old address as DAE's does. Once Coolify shows `authorizer` healthy on `auro-uat`, restart the gateway on the VM, as `auro`, where `<compose-project>` is the `auro-uat` resource's UUID, as in [Resetting UAT](#resetting-uat). The project's label keeps another resource's gateway on the same server out of it, and the name printed must be exactly one. Plain `docker` works once [Resetting UAT](#resetting-uat)'s once-per-VM step has run; until then, put `sudo` before each `docker`:

```bash
gw=$(docker ps --filter label=com.docker.compose.project=<compose-project> --filter label=com.docker.compose.service=agentgateway --format '{{.Names}}'); echo "$gw"
docker restart "$gw"
```

Then, once the gateway's domain is set ([UAT's public addresses](#uats-public-addresses)), check the public route answers. An MCP `initialize` with no token must get 401:

```bash
curl -sS -o /dev/null -w '%{http_code}\n' https://auro-northwind-gateway.typeb-lab.online/mcp \
  -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "check", "version": "1"}}}'
```

That proves Coolify's route, the listener and the token check, and nothing behind them. A 401 comes before the Authorizer is asked, so it passes even with the old address, which is why the restart comes first. The deploy's own check reads nothing of the gateway's.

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

On UAT, use `https://auro-northwind.typeb-lab.online`, and `https://login.microsoftonline.com/<tenant>/v2.0/.well-known/openid-configuration` for the issuer, which must report `ISSUER_URL` exactly.

## Rolling back

Set `IMAGE_TAG` on the Coolify resource to an earlier immutable tag, such as a 12-character sha, and redeploy. Set it back to `dae` once a fixed build has been pushed. While it's pinned, a deploy run still pushes but fails its version check, because DAE stays on the pinned tag.

UAT rolls back the same way, on `auro-uat`, to an earlier UAT build's `:<sha12>`, which the run's summary lists. Never `:X.Y.Z`: it moves with every build from the frozen branch, so within one release it redeploys the latest build, and `/healthz` reports the same version either way. A fix goes to the frozen branch by PR, with a twin PR to `develop` (ADR-003).

Coolify holds an environment change until the next deploy. So set `IMAGE_TAG` back to `uat` on `auro-uat` just before the fix's release, and don't redeploy. UAT keeps running the pin until the release's deploy, which applies the tag and the fix together. A redeploy in between would pull `uat`, which still points at the build being rolled back. Unlike DAE, a release from the same frozen branch passes its version check even if the pin is left in, because every build from that branch reports `X.Y.Z`, so a green run isn't proof the fix is on UAT. Once the run passes, check on the VM that the registry runs the fix's commit, which starts with that run's `<sha12>`:

```bash
sudo docker ps -q --filter label=com.docker.compose.service=registry | xargs sudo docker inspect --format '{{index .Config.Labels "org.opencontainers.image.revision"}}'
```

A tag from before AURO-7 has no `auro-agentgateway`, so a deploy pinned to one fails. To go back that far, revert AURO-7's commit on `develop` instead, deploy, and check the `agentgateway` container is gone, stopping it from Coolify's page if it's left running. If a gateway key may have been used by someone else, put the placeholders back, redeploy, and rotate that key at its provider.

A tag from before AURO-117 has no `auro-case-system`, so a deploy pinned to one fails. To go back that far, revert AURO-117's commit on `develop` instead, deploy, and check the `case-system` container is gone, stopping it from Coolify's page if it's left running.

A tag from before AURO-18 has an Authorizer that exits at once, and `unless-stopped` restarts it in a loop. Pin only to a tag built from AURO-18's merge on, whose Authorizer serves.

A tag from before AURO-8 has a gateway that checks no token. Before pinning one, put the six provider values back to `coolify.env.example`'s placeholders, so that gateway never holds real keys.

On UAT, the gateway rolls back in this order (AURO-122):

1. **Just the gateway.** On `auro-uat`'s Domains page, remove `agentgateway`'s domain entry, then redeploy, which takes `/mcp` off the internet. A container keeps the routing it was created with, so the entry goes only with the redeploy. The gateway still runs on the stack's network, and the rest of UAT keeps running, because no service depends on it. To take the gateway away too, remove its container on the VM, as `auro`, where `<compose-project>` is the `auro-uat` resource's UUID, as in [Resetting UAT](#resetting-uat). Stopping it isn't enough, because a reset starts every container in the project, stopped ones too. A redeploy brings it back, so remove it again after one:

   ```bash
   docker rm -f $(docker ps -aq --filter label=com.docker.compose.project=<compose-project> --filter label=com.docker.compose.service=agentgateway)
   ```

2. **The whole release.** Pin `IMAGE_TAG` on `auro-uat` to the previous frozen branch's last UAT build, its `:<sha12>`, because `uat` would still pull the newer branch's images. Re-point the resource's branch at the previous frozen branch, and redeploy. Then check the `agentgateway` and `teams-bot` containers are gone, and if one is left, remove it with step 1's command, naming that service, because a stopped one would start again at the next reset. If AURO-123's task 4.3 has moved the Azure Bot's endpoint to UAT, move it back to DAE, as "Moving back" in [UAT's public addresses](#uats-public-addresses) says, or Teams cards stop.
3. **Before the next reset,** remove the two agents' lines from `uat-seed.env`, because a reset from before AURO-122 refuses any line but its four.

Rolling back an image doesn't roll back Keycloak's database or Auro's schema. The older build's `migrate` finds nothing to run and exits 0, and the older build runs on the newer schema. While DAE is disposable, until Sprint 2, roll the schema back by dropping the `auro` database, creating it again, running the bootstrap in it, redeploying and seeding. The login survives, because roles belong to the server, not the database. After that, it's `goose down` of the offending migration. Never step down past the decisions migration on a database with real records: its Down drops the decision log.

## Resetting UAT

`scripts/uat-reset.sh` gives the demo its starting state. It rebuilds UAT's `auro` database from the migrations and the Northwind seed, with the demo tenant's settings. The acceptance run resets between its two runs of the demo.

The reset needs `auro-uat-vm` running, so start it first, as in [Starting and stopping UAT](#starting-and-stopping-uat).

| A reset keeps | A reset drops |
|---|---|
| The `evidence-packs` volume, so the evidence pack still downloads | Every row in `auro`: sessions, decisions, approvals, Connect's cursors, and whatever the demo made. And the case system's notes, because its container restarts |
| The three logins and their passwords, because roles belong to the server | |
| The server's mark, `auro.environment`, on the `postgres` database | |

**Once per laptop.** Run the reset from Linux, macOS or WSL, as `auro` on the VM. Git Bash won't do, because it reports every file as readable by others, so the values file's check refuses it.

**Once per VM.** `auro` needs to run `docker` without sudo. Docker's socket is root's, and `auro` already has sudo with no password, so this adds nothing it can't already do. On the VM:

```bash
sudo usermod -aG docker auro
```

Sign out and in again. Check: `docker ps` works without sudo.

**The values file.** `~/.config/auro/uat-seed.env` on the laptop, mode 600, never in the repo, with a copy in Vaultwarden. The reset refuses it if anyone but its owner can read or write it, and refuses any line but these six, each `NAME=value` with no quotes:

| Setting | Holds |
|---|---|
| `AURO_SEED_ISSUER` | The demo tenant's v2.0 issuer, `https://login.microsoftonline.com/<tenant>/v2.0`, the same as `ISSUER_URL` on the `uat` environment, exactly. The seed makes its identities and group mappings under it, so with any other value no sign-in finds its seeded person, and from AURO-8 every gateway call is `unknown_principal` |
| `AURO_SEED_MICROSOFT_TENANT` | The demo tenant's ID |
| `AURO_SEED_MICROSOFT_PEOPLE` | The object IDs of `maya.chen`, `jordan.blake` and `priya.nair` in the demo tenant, in the format AURO-76's seed reads |
| `AURO_SEED_MICROSOFT_LABELS` | The demo tenant's label IDs for the seed's label mappings, in the format AURO-76's seed reads |
| `AURO_SEED_INTAKE_AGENT_CLIENT_ID` | The Northwind intake agent app's client ID, from Vaultwarden, so the seed names the intake agent by the `azp` its Entra token carries (AURO-122) |
| `AURO_SEED_APPLICANT_HELPER_CLIENT_ID` | The Applicant helper's connector app's client ID, from Vaultwarden, for the same reason |

The seed reads the middle three only once AURO-76's seed is on the frozen branch, but the reset wants the first four. The last two are a pair: with neither, the reset prints a line naming both and `unknown_principal` before it changes anything, because the seed then names the agents `intake-agent` and `applicant-helper`, and their Entra tokens are refused as that. With one alone, or one that isn't a lower-case GUID, it refuses and changes nothing. Make the file empty with its mode first, then fill it in an editor, never with `echo`, which leaves the values in the shell's history:

```bash
mkdir -p ~/.config/auro && touch ~/.config/auro/uat-seed.env && chmod 600 ~/.config/auro/uat-seed.env
```

**Run it** from a checkout of the frozen branch UAT runs, and type `uat` at its prompt:

```bash
scripts/uat-reset.sh auro@<vm-ip> <postgres-container> <compose-project>
```

`<vm-ip>` is `tofu output -raw public_ip`. `<postgres-container>` is the `auro-uat-postgres` container, which Coolify names by the resource's UUID. `<compose-project>` is the `auro-uat` resource's UUID, which Coolify uses as the compose project's name. A project whose containers include no `migrate` is refused before anything changes, but one with no containers at all, such as a mistyped UUID, still drops the database before the reset stops at `migrate`, so check both on the VM first. The first must print a `postgres:16` image, and the second a container for each of `migrate`, `registry`, `authorizer`, `case-system`, `connect`, `evidence`, `redact`, `teams-bot` and `agentgateway`:

```bash
docker inspect --format '{{.Config.Image}}' <postgres-container>
```

```bash
docker ps -a --filter label=com.docker.compose.project=<compose-project> --format '{{.Names}}'
```

The reset checks the server's mark and stops unless it's `uat`, asks for `uat`, and reads the values file. Then it stops `auro-uat`'s containers, drops `auro` and creates it again with the bootstrap, runs `migrate`, and seeds with the values file's settings. Only then does it start the rest and wait until each is healthy, because the Authorizer is healthy only once it holds the seed's rules. Last, it prints the row count of each table the seed writes. Every SQL goes over SSH on standard input, so no value from the file is on a command line. If the reset stops partway, run it again: the mark is on a database it never drops, so the guard still passes, and it starts over.

Check: `auth.session` is empty, each service on `auro-uat` is healthy in Coolify, the evidence pack still downloads from the console, and the reset's output has no line naming `unknown_principal`. Once the gateway's domain is set, the `initialize` in [Releasing to UAT](#releasing-to-uat) still gets 401.

## Adding the approvers' Microsoft identities to the running DAE

The Teams bot reaches an approver by their identity in the demo tenant, which the seed adds when `auro.seed_microsoft_tenant` and `auro.seed_microsoft_people` are set. DAE was seeded before the demo tenant existed, and a second run of the seed fails on its fixed ids. Do this once, before the first approval that should reach Teams. Without it, no card is sent, and a press answers that the approval wasn't sent to that person.

In the Postgres terminal, open `psql -U postgres -d auro` and add an identity for Jordan Blake, the approver, and one for Priya Nair, who the walkthrough forwards a card to. On 19 Nov Teams offered no Forward on the card, so that step wasn't run on DAE. Use the demo tenant's ID exactly as the bot's `ENTRA_TENANT_ID` has it, and each person's object ID from the tenant's Users page. Running it twice changes nothing. Neither ID goes in the repo.

```sql
SET ROLE auro_migrate;
INSERT INTO registry.principal_identity (id, principal_id, issuer, subject, kind, source, created_at)
SELECT gen_random_uuid(), p.id, 'https://login.microsoftonline.com/<demo tenant ID>/v2.0', who.object_id, 'oidc', 'seeded', now()
FROM (VALUES ('jordan.blake', '<object ID of Jordan Blake>'), ('priya.nair', '<object ID of Priya Nair>')) AS who (key, object_id)
JOIN registry.principal p ON p.key = who.key AND p.type = 'person'
ON CONFLICT (issuer, subject) DO NOTHING;
```

Check each person against their own object ID, because a count would pass with the two swapped, and then Priya's press would be recorded as Jordan's:

```sql
SELECT p.key, i.subject FROM registry.principal_identity i JOIN registry.principal p ON p.id = i.principal_id WHERE i.issuer LIKE 'https://login.microsoftonline.com/%' ORDER BY p.key;
```

It prints two rows, and `jordan.blake` and `priya.nair` each show their own object ID from the tenant's Users page. If a person shows another ID, or there's a third row, the two were swapped or an older row is still there. Fix that row before the first approval goes to Teams.

## The Teams bot

The bot (AURO-29) sends an approver a card in Teams and reports their press to the registry. Three things exist once per tenant, made by hand as [Entra apps](../deploy/entra/README.md#teams-bot) describes, and both environments share them:

| Thing | In the demo tenant |
|---|---|
| The Entra app | `Auro Teams bot`, single tenant, with a client secret that expires on 15 Feb 2027 |
| The Azure Bot | `auro-teams-bot`, in the resource group `auro-bot-rg`, on the Auro UAT subscription. OpenTofu doesn't manage either, so a `tofu destroy` of UAT leaves the bot alone |
| The Teams app | `Auro Approvals`, in the tenant's catalogue since 18 Nov. Jordan Blake has it since 19 Nov, added to his account by hand. The setup policy `Auro approvers` was assigned to him on 18 Nov and hadn't installed it a day later, so don't rely on the policy for a new approver. Maya Chen has it since 25 Nov, added to her account by hand from Built for your org, so she's told when her approval is decided (AURO-163). After the demo, remove it from both accounts |

One bot serves DAE and UAT, and an Azure Bot has one messaging endpoint. So cards work on whichever environment the endpoint names, never on both. Port 3978 and `/api/messages` are the bot's own.

**The values.** Each environment has its own two tokens. Make one with its hash:

```bash
python3 -c 'import hashlib, secrets; t = secrets.token_urlsafe(32); print(t, hashlib.sha256(t.encode()).hexdigest())'
```

| On | Value | Set to |
|---|---|---|
| `registry` | `AURO_INTERNAL_ADDR` | `:8081`, with its colon. Without it the registry opens no internal listener: the card still arrives, but a press can't be recorded. As `8081` the registry stops at start-up, console included |
| `registry` | `AURO_TEAMS_BOT_URL` | `http://teams-bot:8080`. Empty, no card is sent, and approvals wait in the console inbox |
| `registry` | `AURO_TEAMS_BOT_NOTIFY_TOKEN` | The first token, as a secret |
| `registry` | `AURO_TEAMS_BOT_TOKEN_SHA256` | The second token's hash |
| `teams-bot` | `AURO_INTERNAL_API_URL` | `http://registry:8081` |
| `teams-bot` | `AURO_TEAMS_BOT_NOTIFY_TOKEN_SHA256` | The first token's hash |
| `teams-bot` | `AURO_TEAMS_BOT_TOKEN` | The second token, as a secret |
| `teams-bot` | `TEAMS_BOT_CLIENT_ID`, `TEAMS_BOT_CLIENT_SECRET` | The Entra app's client ID, and its secret as a locked secret variable |
| `teams-bot` | `ENTRA_TENANT_ID` | The demo tenant's ID, exactly as the seed has it, in the same case. Issuers are compared as strings, so a difference shows only as a card that never arrives |

With none of the bot's five own values set, it serves `/healthz` and nothing else. With any set, it needs all of them and `ENTRA_TENANT_ID`, and stops at start-up naming the first that's missing or has a stray space or newline.

**On DAE.** After the first deploy from `develop` that carries the bot:

1. **The values.** Set the ten above on `auro-dae`, and check `AURO_INTERNAL_ADDR` is among them. Coolify lists every variable twice, under Production and under Preview deployments. DAE reads only Production. `ENTRA_TENANT_ID` is already there, empty, as one of Connect's values: fill that one, and don't add a second.
2. **The domain.** On `auro-dae`, in the resource's Domains, add one for `teams-bot`: protocol `https`, domain `auro-dae-bot.typeb-lab.online` with no `https://`, and port `3978`. Coolify also saves a `www.` twin, a name that doesn't resolve, so delete that row. Then redeploy. The record exists, proxied like `auro-dae`. Port 8080 gets no domain.
3. **The endpoint.** On the Azure Bot, check Settings, Configuration, Messaging endpoint is `https://auro-dae-bot.typeb-lab.online/api/messages`.
4. **The identities.** Run [Adding the approvers' Microsoft identities to the running DAE](#adding-the-approvers-microsoft-identities-to-the-running-dae).
5. **Check.** `curl -s https://auro-dae-bot.typeb-lab.online/healthz` prints the bot's health. `curl -s -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' -d '{}' https://auro-dae-bot.typeb-lab.online/api/messages` prints `401`, and the same for `/api/notify` and `/docs` prints `404`. Without a JSON body `/api/messages` answers `500`, because the Teams SDK reads the body before it checks the token. Then run the walkthrough in AURO-29's `design.md`, under "Test strategy".

## UAT's public addresses

The tech lead makes every DNS change. The zone is `typeb-lab.online`, on Cloudflare, and every UAT record is DNS only, not proxied, so it resolves to the VM and Coolify's proxy gets its certificate. Send the tech lead the VM's IP, from `tofu output -raw public_ip`, for each record.

| Address | Service | Set up |
|---|---|---|
| `auro-northwind.typeb-lab.online` | `registry`, the console | Before the first deploy, in step 10 of [UAT's first-time setup](#uats-first-time-setup) |
| `auro-northwind-bot.typeb-lab.online` | `teams-bot` | Below, by Tue 24 Nov, in AURO-123's task 4.2 |
| `auro-northwind-gateway.typeb-lab.online` | `agentgateway`'s MCP listener, port 4002, `/mcp` only, which Copilot Studio's tools reach over public HTTPS. The root, `/healthz` and port 4000 stay unpublished, and the root gets the proxy's 503 | By AURO-122, once the release carrying it runs on UAT. On `auro-uat`'s Domains page, add the domain to `agentgateway` with protocol `https`, port `4002` and path `/mcp`, and remove the `www.` entry Coolify adds beside it, which has no record. Then, under Advanced, Proxy, set Path prefixes to "Keep paths as-is", and redeploy. Coolify's default strips `/mcp` before the gateway sees it (AURO-122, task 2.1). Check: the `initialize` in [Releasing to UAT](#releasing-to-uat) gets 401, and the console still signs in |

The demo has no live hook, so nothing moves by DNS on Thu 26 Nov. If AURO-77 needs a name later, it's `auro-hook.typeb-lab.online`.

**The Teams bot on UAT.** By Tue 24 Nov, in AURO-123's task 4.2, once a frozen branch holds AURO-28 and AURO-29. [The Teams bot](#the-teams-bot) has what exists already and the values.

1. **The record.** Ask the tech lead for `auro-northwind-bot.typeb-lab.online`'s record. Check: `dig +short auro-northwind-bot.typeb-lab.online` prints the VM's IP.
2. **The values.** Set the other nine on `auro-uat`, under Production as on DAE, with UAT's own two tokens. `ENTRA_TENANT_ID` is already set, for the console's sign-in, and the bot reads the same one. `AURO_TEAMS_BOT_URL` stays empty until this step. The seed's values put Jordan's identity on his principal, so UAT needs no one-off step. Check, in a shell that holds both: the bot's `ENTRA_TENANT_ID` equals `AURO_SEED_MICROSOFT_TENANT` in `uat-seed.env`, the same GUID in the same case.
3. **The domain.** On `auro-uat`, in the resource's Domains, add one for `teams-bot`: protocol `https`, domain `auro-northwind-bot.typeb-lab.online` with no `https://`, and port `3978`. Coolify also saves `www.auro-northwind-bot.typeb-lab.online`, a name that doesn't resolve, so delete that row. Deleting a row removes only its own name. Then redeploy.
4. **The Azure Bot's endpoint.** Tell AURO-29's owner first, because DAE's cards stop. Then, on the Azure Bot resource, set Settings, Configuration, Messaging endpoint to `https://auro-northwind-bot.typeb-lab.online/api/messages`, or:

   ```bash
   az bot update -g auro-bot-rg -n auro-teams-bot --endpoint https://auro-northwind-bot.typeb-lab.online/api/messages
   ```

5. **The Teams app.** It was uploaded on 18 Nov, so check it's there: in Teams, Apps, Built for your org lists `Auro Approvals`. AURO-29's owner confirms Jordan has it, and Maya too since AURO-163, before this step. Without it, Teams refuses the card, or Maya's message, and none arrives.
6. **Check.** Run [The public addresses](../demo/northwind/WALKTHROUGH.md#the-public-addresses) in the walkthrough.

**Moving back.** Set the messaging endpoint back to `https://auro-dae-bot.typeb-lab.online/api/messages`, as in step 4. If UAT is destroyed after the demo, the tech lead deletes UAT's records.

## Keycloak's realm

`config/keycloak/auro-realm.dae.json` is imported only when the realm doesn't exist yet. A later edit to that file doesn't reach a running DAE, and the start-up log says `Realm 'auro' already exists. Import skipped`. So a realm change takes two edits: one in the admin console, and one in the file, so a rebuilt DAE gets it too. While DAE is disposable, dropping the `keycloak` database and redeploying also works.

The file differs from the local realm in four ways only: TLS is required for external clients, it has its own display name, the client's URLs come from `AURO_PUBLIC_URL`, and the users' password comes from `KEYCLOAK_DAE_USER_PASSWORD`. Make role, client and user changes in both files.

Don't change `KEYCLOAK_PUBLIC_URL` once people have signed in. It is the issuer, and a new issuer orphans every identity under the old one.

## Values

| Value | Lives in | Secret |
|---|---|---|
| `REGISTRY_USERNAME`, `REGISTRY_PASSWORD` | GitHub repo secrets | Yes |
| `COOLIFY_API_TOKEN` | GitHub `dae` and `uat` environments | Yes |
| `COOLIFY_WEBHOOK_URL`, `AURO_PUBLIC_URL`, `ISSUER_URL` | GitHub `dae` and `uat` environment variables | No |
| Everything in `deploy/compose/coolify.env.example` | The `auro-dae` Coolify resource | Those marked `SECRET` |
| Everything in `deploy/compose/coolify.uat.env.example` | The `auro-uat` Coolify resource | Those marked `SECRET` |
| `AURO_SEED_ISSUER`, the three `AURO_SEED_MICROSOFT_*` settings and the two agents' `AURO_SEED_*_CLIENT_ID` settings | `~/.config/auro/uat-seed.env` on the laptop of whoever resets UAT, and Vaultwarden | No, but never in the repo |

The runner never sees a runtime secret or a database credential. Only `migrate` holds `AURO_MIGRATE_DATABASE_URL`, only `registry` holds `DATABASE_URL`, only `authorizer` holds `AURO_AUTHORIZER_DATABASE_URL`, and only `agentgateway` holds the model providers' credentials. On UAT there's no such credential to hold: the gateway reaches Azure as the VM's managed identity, and any container on the VM can ask the metadata endpoint for that identity's token, as AURO-62 accepted for AURO-4 (AURO-122, task 0.3).
