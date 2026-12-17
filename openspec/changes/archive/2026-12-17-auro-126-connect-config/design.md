# Design: AURO-126 Connect's config file on DAE and UAT

## Interfaces

No contract change. Both Coolify files gain the same lines:

```yaml
services:
  connect:
    # ...as today, plus:
    configs:
      - source: connect_config
        target: /etc/auro/connect.toml

configs:
  # Connect's config file, from one Coolify variable (AURO-126). Unset or empty,
  # it's a comment, so a deploy still comes up, and Connect reads nothing while
  # CONNECT_CONFIG is empty.
  connect_config:
    content: "${CONNECT_CONFIG_TOML:-# Connect has no config file (AURO-126)}"
```

| Variable | Holds |
|---|---|
| `CONNECT_CONFIG_TOML` | New. The config file's text, as a Literal, multiline Coolify variable. Site URLs and `${NAME}`s, never a secret. Empty in `coolify.env.example` |
| `CONNECT_CONFIG` | As today. `/etc/auro/connect.toml` turns Connect on, and empty keeps it off |

`coolify.uat.env.example` is unchanged: it lists no Connect value today, and every one has a default.

## Decisions

1. **A `configs` entry with `content:`, filled from a variable with a default.** This is the ticket's choice of 13 Nov. `content:` on a top-level config is Compose's own key, from Compose 2.23.1, not Coolify's, so `docker compose config` accepts it. A local run on 16 Dec, on Compose 2.40.3, found that with the variable unset, absent from the env file, or empty, the file is the placeholder comment and `config -q` exits 0. That settles the ticket's first trap, where `up` failed on an undefined variable. The trap came from `environment:` as the source, which has no default.
2. **`CONNECT_CONFIG` stays the switch.** The mount changes nothing until `CONNECT_CONFIG` names the file, so DAE and UAT come up unconfigured, as today, until both are set. If `CONNECT_CONFIG` is set and the text is missing, Connect reads the placeholder and stops at start-up naming the first missing setting (AURO-76), so a half-done setup fails loudly.
3. **`${CONNECT_CERTIFICATE}` reaches the container as written.** In the same local run, a value from the process environment or a single-quoted env-file value kept it. A double-quoted env-file value had it replaced by the certificate, which is the ticket's second trap. Coolify writes the env file, so the trial sets the variable as Literal and multiline, and checks the file with a placeholder certificate before the real one is set (task 2.3). It tries the text as written first. If the name is filled in, the fix needs no code: in a double-quoted value, `$${CONNECT_CERTIFICATE}` or `\${CONNECT_CERTIFICATE}` reached the container as `${CONNECT_CERTIFICATE}` in the same local run. The escape is only for that case, because in a single-quoted value it would arrive as written and break the name. Either way, Connect refuses a filled-in name at start-up ("credential.pem must be one ${NAME}"), so the mistake can't pass silently.
4. **Read-only, and readable by Connect's user.** Compose writes the file with mode 0444, owned by root. In the local run, a non-root user read it. It holds no secret.
5. **The trial is on DAE, on the built file, before the final PR.** DAE's Compose resource ("Platform", in Coolify v4.7.11's `dae` environment) reads its compose file from its own branch, so Thahsan points it at `AURO-126/kasun/ConnectConfig` for the trial, then back at `develop`. "Show Deployable Compose" shows whether Coolify kept `configs`, before anything deploys. The ticket asked for a trial before building, and for any Coolify limit to be reviewed with Thahsan first. The build is about 150 lines, so trying the real file shows more in the same time. Thahsan agreed that order on #620, and chose DAE over a throwaway resource, which would need every value and a database of its own, when DAE is what needs proving. A trial deploy restarts DAE's services, so it runs at a time agreed with whoever is checking on DAE then.
6. **Coolify is told about the variable by hand.** Coolify's docs describe finding variables in a service's `environment:`, not in a top-level `configs`, so the steps add `CONNECT_CONFIG_TOML` on the resource's Environment Variables page rather than waiting for Coolify to list it.
7. **No check prints the file.** The config names the tenant's sites, so each walkthrough checks it with `grep -c` in Coolify's terminal for `connect`, which prints a count and never the text. Connect's image is `python:3.13-slim`, which has `grep`.

## Test strategy

- `scripts/check-connect-config.sh`, in `make check-deploy`, runs the two machine scenarios on both files. It fails if the default goes, the mount moves, or the text changes on the way.
- The locked suites that read the Coolify files, AURO-7, AURO-8, AURO-29, AURO-62, AURO-67, AURO-114 and AURO-122, pass, or fail only as they do on the merge base. AURO-67's "Coolify's compose file fails loudly" already fails on `develop` at 0fe9aaf7, because its test wants `migrate`'s command as `/registry -migrate`. That failure goes in `deviations.md`, and isn't fixed here. In his review of #620, Thahsan built this design's lines into a copy of both files: the drift check, AURO-62's and AURO-122's suites, and AURO-7's deploy tests passed.
- Walkthroughs: the DAE trial (task 2), and the first UAT deploy that carries this (task 3.3).

## Non-functional requirements

- **Security:** the file holds site URLs and `${NAME}`s only. Every secret stays in its own locked Coolify variable (ADR-006). `CONNECT_CONFIG_TOML` is still locked in Coolify, because the sites are the tenant's. The check script uses Northwind values and prints only names.
- **Privacy:** no personal information. **Performance, accessibility:** N/A.

## Rollout and rollback

First the trial on DAE (task 2), then the final PR before Friday's cut, so 0.8.0 takes it to UAT. UAT's `CONNECT_CONFIG` is empty, so Connect stays off there until it's set. Setting the text alone turns nothing on (decision 2). The timing is tight: the plan's approval on Thu 17 Dec, then the code, the trial and the final PR by the cut. If any of them slips, it goes in 0.8.1 on 4 or 5 Jan. Rollback: emptying `CONNECT_CONFIG` and redeploying turns Connect off, with no change to the deploy files. Reverting the PR removes the mount.

## Observability

Nothing new. Connect logs a `connect.run` line for each run, and at start-up a `ConfigError` that names the setting. If this is wrong, it shows within an hour:
- A mount Coolify can't deploy fails `deploy.yml`'s check straight away, because the environment never reports the new version.
- A half-set Connect shows as restarting in Coolify, with the `ConfigError` in its log.
- A configured Connect that can't read the tenant still logs `connect.run` lines, within seconds, because each source runs at start-up and every run writes one, whatever happens to it. Their `outcome` isn't `ok`: a certificate Entra refuses gives `microsoft_unauthorized`, and a token Auro refuses gives `auro_unauthorized`. So the walkthroughs check for `outcome` `ok` on `interaction_export`, the source the 8 Jan demo shows, not just for a line. The line holds counts, ids and a code only, so reading it in Coolify's log is safe.

## Risks

1. **Coolify drops or rewrites a top-level `configs`.** Task 2.1 sees it in "Show Deployable Compose" before any deploy. Then the stop-and-amend below applies.
2. **Coolify double-quotes the value, so the certificate is filled in.** Connect refuses to start. Task 2.3 uses a placeholder certificate, so DAE's real key is never written into the file, and the escape in decision 3 fixes it with no plan change.
3. **Compose before 2.23.1 on DAE's or UAT's server.** It doesn't know `content:`. Task 0.2 checks both servers.
4. **UAT's deploy of 0.8.0.** UAT's Coolify reads the same file, so before he deploys, Thahsan checks "Show Deployable Compose" on UAT's Compose resource as in task 2.1.

## Stop and amend, specific to this plan

- If Coolify can't carry a top-level `configs` entry, the fallback is Connect reading its text from a variable itself. That changes Connect's interface, so it needs a plan PR first.

## I'm not sure about

Kasun's open points, with Thahsan's answers from #620:

- **Pointing DAE at my branch.** Kishon checks AURO-238 on DAE, and Sabesan uses it too. Each trial deploy restarts DAE's services for a few minutes. Answer: use DAE, at a time we agree (task 2.0). A throwaway resource would need every value and a database of its own, and DAE is what needs proving. Pointing it back at `develop` stays a step of its own (task 2.5).
- **How Coolify writes a multiline value.** I don't know whether Coolify v4.7.11 puts a Literal, multiline value in the env file in single or double quotes. That decides whether the escape in decision 3 is needed. Answer: Thahsan doesn't know either, so task 2.3 finding out is the right way.
- **UAT in this ticket.** Turning Connect on on UAT for the 8 Jan demo is task 3.3 here. Answer: keep it here. Thahsan widened AURO-126 to UAT on 16 Dec, so Connect reading the tenant on UAT is part of this ticket being done.
