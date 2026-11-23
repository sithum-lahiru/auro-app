# Northwind intake agent

Demo 1's fallback (AURO-150). If the Applicant helper can't call the case system's tools through the gateway, the presenter runs the three beats with this client, as the Northwind intake agent, with no person acted for. Each command is one MCP tool call through the gateway's `/mcp` route, and it says in plain words what Auro did. The plan is AURO-150's, in `openspec/`, and the rules are in [python/CLAUDE.md](../CLAUDE.md).

## Settings

Every setting comes from the environment, so nothing identifying is typed or kept in shell history. Keep them in a file only you can read, outside the repo, and load it before a run:

```bash
mkdir -p ~/.config/auro && chmod 700 ~/.config/auro
# write the variables below into ~/.config/auro/intake-agent.env, then:
chmod 600 ~/.config/auro/intake-agent.env
set -a; . ~/.config/auro/intake-agent.env; set +a
```

| Variable | Laptop | UAT |
|---|---|---|
| `AURO_MCP_URL` | `http://127.0.0.1:4002/mcp` | `https://<gateway-name>/mcp`, as [WALKTHROUGH.md](../../demo/northwind/WALKTHROUGH.md) names it |
| `AURO_TOKEN_SOURCE` | `keycloak` | `entra` |
| `KEYCLOAK_TOKEN_URL` | `http://127.0.0.1:8081/realms/auro/protocol/openid-connect/token` | |
| `KEYCLOAK_INTAKE_AGENT_SECRET` | The `intake-agent` client's secret, `change-me-intake-agent` unless `.env` sets another | |
| `ENTRA_TENANT_ID` | | The demo tenant's ID |
| `INTAKE_AGENT_CLIENT_ID` | | The Northwind intake agent app's client ID |
| `INTAKE_AGENT_CERTIFICATE` | | The path to its certificate and key, under `~/.config/auro/`, from AURO-122's task 1.6 ([deploy/entra/README.md](../../deploy/entra/README.md#northwind-intake-agent)) |
| `AURO_GATEWAY_SCOPE` | | `api://<Auro gateway's client ID>/.default` |

On UAT, the tenant ID, the two client IDs and the certificate with its key come from Vaultwarden. Copy them into the file, never into the repo, a message or the shell's history.

A missing setting, a URL that isn't one or a certificate path that isn't a file stops the client before it sends anything, and names the setting. Write the certificate's path in full or with an unquoted `~`. The client never prints or logs the token, the secret, the tenant or client ID, or the certificate's path, and it logs nothing at all.

On a laptop, start the stack first: `make up`, then `make db-reset`, which also clears any approvals left from earlier runs.

## The beats

Run each from the repo root with `uv run --directory python auro-intake-agent <command>`.

| Command | The call | It prints | Exit |
|---|---|---|---|
| `search` | `search_cases` for A-1042 | The case's summary: the call is allowed | 0 |
| `send` | `send_case_file` for A-1042 | "Auro refused this call:" and the reason, naming `case-files-stay-in-the-agency` | 1 |
| `update` | `update_case` on A-1042 | The reason, naming `case-updates-need-approval` and ending with the approval ID, then "Run `retry` once it's approved, within 15 minutes." | 1 |
| `retry` | The same `update_case` | Once a Finance lead approves, the case system's answer: the call is allowed | 0 |

Anything else is exit 2, with words for what went wrong:

- **"Expected …, got: …"**: Auro answered, but not as the beat expects. "got: refused: Auro blocked this call." on every beat means the Authorizer has no rules: run `make db-reset`, or on UAT, check the reset ran.
- **"The gateway refused the intake agent's token."**, **"Keycloak didn't issue a token."** or **"Entra didn't issue a token."**: check the settings and the certificate.
- **"Auro's check couldn't run: …"**: the gateway or the Authorizer is down. After `update` or `retry`, it can also mean Auro allowed the call and then its reply was lost or the case system failed, which is rare. So check the console's decisions before running it again: an `allow` on "Update a case" means the approval is used, and the next `update` opens a new request.
- **"AURO_APPROVAL_ID isn't an approval ID."**: nothing was sent. Copy the ID from the terminal again, with `read -r`.

## Beat 3, step by step

1. Run `update`. It's held, and a request goes to the Finance lead. Note the approval ID it prints.
2. The Finance lead approves it in the console's inbox. Pick the intake agent's request to call "Update a case", with the ID `update` printed. The seed also leaves a pending sample from the intake agent, to *write* to the case system: leave it alone.
3. Check the request now shows as approved. An approve click that didn't land leaves it pending, and `retry` then says so.
4. Within 15 minutes, run `retry`. It's allowed, and that approval is used.

**If `retry` is still pending,** it prints the approval ID and what to do: that approval isn't approved yet. Wait until it is, then run `retry` again. If it's still pending after that, two old approvals fit at once, so name this one:

```bash
read -r AURO_APPROVAL_ID   # paste the ID retry printed
export AURO_APPROVAL_ID
uv run --directory python auro-intake-agent retry
unset AURO_APPROVAL_ID
```

Never set `AURO_APPROVAL_ID` before the approval is approved. The attempt is refused, "The approval token isn't valid.", and recorded as a deny in the console's decisions. If `retry` prints a different ID from the one `update` printed, a new request has gone to the Finance lead, because the first was denied, ran out or was used.

**If `update` goes straight through,** an approval left from an earlier run let it through: the case was updated, and that approval is now used. Run `update` again, and this time it's held.

**A third run** of beat 3 after `retry` succeeds opens a new request, and the Finance lead gets a second card.

## Rehearsals

Leftover approvals change what beat 3 shows, and there are two kinds:

- **One nobody answered** lasts a day. Until then, `update` reuses it: no new card, and the inbox shows the rehearsal's request and time. Deny it in the console's inbox.
- **One approved but never used** lasts 15 minutes. It doesn't show in the inbox, which lists pending approvals only, so an empty inbox doesn't rule it out. Run `retry` to use it up, or wait 15 minutes.

So always finish beat 3 in a rehearsal. Before the demo, after the last rehearsal on Mon 30 Nov, which is within a day of the demo, clear both kinds, unless a UAT reset runs in between:

- [ ] The console's inbox has no pending request from the intake agent to call "Update a case". The seeded *write* sample stays, and doesn't affect beat 3.
- [ ] 15 minutes have passed since the last approval, or the last `retry` went through.
