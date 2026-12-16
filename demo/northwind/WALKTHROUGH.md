# Northwind walkthrough

The checks on UAT that a machine doesn't run, in the order they're first run. Each step has a pass mark. AURO-123 runs every section from standing UAT up to the acceptance run, and AURO-20 runs the last. Record each run's results on the section's ticket, never here, and never with the demo tenant's IDs.

| Section | Runs |
|---|---|
| [Azure](#azure) and [Entra](#entra) | After `tofu apply` and the console app's setup, and again before Thu 26 Nov |
| [Sign-in](#sign-in) and [The reset](#the-reset) | After UAT's first deploy, and again before Thu 26 Nov |
| [The public addresses](#the-public-addresses) | Thu 26 Nov, once the Teams app is in |
| [The acceptance run](#the-acceptance-run), with [the script](#the-script) | Fri 27 Nov, and the recorded rehearsal on Mon 30 Nov |
| [The intake agent, for a person](#the-intake-agent-for-a-person) | AURO-20's tasks 3.3 on a laptop stack and 3.4 from a laptop against UAT, once each |

## Azure

Run these after `tofu apply` ([deploy/tofu/README.md](../../deploy/tofu/README.md)), from Git Bash at the repo root, with `az login` done.

1. **Nothing has drifted.**

   ```bash
   tofu -chdir=deploy/tofu/uat plan -var-file=uat.tfvars -detailed-exitcode
   ```

   Pass: `No changes.`, and exit code 0.

2. **The network.**

   ```bash
   az network nsg rule list -g auro-uat-rg --nsg-name auro-uat-nsg --include-default -o table
   ```

   Pass: the only Allow rules before `deny-rest` at 4096 are `web`, TCP 80 and 443 from `*`, and `ssh`, TCP 22 from `ssh_sources`. Azure's default rules come after `deny-rest`, so they never apply, and no rule opens 5432.

3. **The deployments.**

   ```bash
   az cognitiveservices account show -g auro-uat-rg -n auro-uat-openai --query "{location: location, disableLocalAuth: properties.disableLocalAuth}"
   az cognitiveservices account deployment list -g auro-uat-rg -n auro-uat-openai --query "[].{name: name, model: properties.model.name, version: properties.model.version, sku: sku.name}" -o table
   ```

   Pass: `canadaeast` and `true`, then exactly two rows, `gpt-4.1-mini` 2025-04-14 and `gpt-4o` 2024-11-20, both `Standard`.

4. **No key in state.**

   ```bash
   tofu -chdir=deploy/tofu/uat state pull | grep -c -E '"(primary|secondary)_access_key": "[^"]+"'
   ```

   Pass: `0`. Only the count is printed, because state holds the demo tenant's IDs.

The rest run on the VM, through `ssh auro@<public_ip>`. Set these from `tofu output` on your laptop. They're the demo tenant's values, so they stay in that shell:

```sh
export GATEWAY_CLIENT_ID=<gateway_identity_client_id>
export CONSOLE_CLIENT_ID=<console_identity_client_id>
export OPENAI_ENDPOINT=<openai_endpoint>
token() { # an identity's token for the OpenAI account, from the metadata service
  curl -s -H Metadata:true "http://169.254.169.254/metadata/identity/oauth2/token?api-version=2018-02-01&resource=https%3A%2F%2Fcognitiveservices.azure.com&client_id=$1" |
    sed -n 's/.*"access_token":"\([^"]*\)".*/\1/p'
}
chat() { # one chat completion, then the HTTP status
  curl -s -w '\n%{http_code}\n' "${OPENAI_ENDPOINT%/}/openai/deployments/gpt-4.1-mini/chat/completions?api-version=2024-10-21" \
    -H "$1" -H 'Content-Type: application/json' \
    -d '{"messages": [{"role": "user", "content": "Say hello to Northwind Housing Agency"}]}'
}
```

5. **The gateway identity calls a model.** `chat "Authorization: Bearer $(token "$GATEWAY_CLIENT_ID")"`. Pass: a completion, then `200`.
6. **A key doesn't work.** `chat "api-key: not-a-key"`. Pass: `401` or `403`. A made-up key gets that whether or not local auth is off, so this only shows the call is refused. Step 3's `disableLocalAuth: true` is what proves no key can work.
7. **The console identity has no model access.** `chat "Authorization: Bearer $(token "$CONSOLE_CLIENT_ID")"`. Pass: `401` or `403`.
8. **From a container.** Start one on Docker's bridge network, define `token` and `chat` in it as above, and repeat steps 5 to 7. This proves a container reaches the metadata service through the host before any service depends on it.

   ```sh
   docker run --rm -it -e GATEWAY_CLIENT_ID -e CONSOLE_CLIENT_ID -e OPENAI_ENDPOINT --entrypoint sh curlimages/curl:8.11.1
   ```

   Pass: the same three results.

## Entra

Run these after the console app's UAT setup in [deploy/entra/README.md](../../deploy/entra/README.md).

9. **The trust from the VM.** Run that file's UAT step 4 on the VM. Pass: `200`.
10. **The console app holds no secret.** Run its UAT step 5 on your laptop. Pass: two empty lists, then one credential, whose subject is the console identity's principal ID and whose audience is `api://AzureADTokenExchange`.

## Sign-in

Run these after UAT's first deploy. First check the deploy itself, as [Verifying](../../docs/DEPLOYMENT.md#verifying) does on UAT. Pass: the run from the frozen branch passed, `/healthz` reports its `X.Y.Z`, `/` answers 302 to `/auth/login?return_to=%2F`, and the demo tenant's discovery document reports `ISSUER_URL` as its issuer.

Use a new private browser window for each account, and open `https://auro-northwind.typeb-lab.online`. They need AURO-76's seed on the frozen branch, and without it a sign-in makes a new `observed` person instead of finding the seeded one.

The queries only read. Run them in `psql -U postgres -d auro`, in the `auro-uat-postgres` terminal in Coolify. This one shows the newest session:

```sql
SELECT p.key, p.source, s.roles FROM auth.session s JOIN registry.principal p ON p.id = s.principal_id ORDER BY s.created_at DESC LIMIT 1;
```

11. **An assigned person.** Sign in as the Northwind admin account. Pass: the browser goes to `login.microsoftonline.com` and back to the console, `/api/v1/me` in the same window answers `{"displayName":"Maya Chen","roles":["admin"]}`, and the query shows `maya.chen`, `seeded` and `{admin}`.

    Then, still as the admin, open `/decisions`, filter Result to "Sent for approval", and open the newest row, scene 4's (AURO-64). The older rows are the seeded week's case updates, each already answered (AURO-63). Pass: the detail panel lists Approval as "Needs approval", and Expires with a time a day after the last reset. The seeded approval expires a day after the seed, so run this within a day of a reset.

    Then open `/approvals` and select the seeded row (AURO-132, AURO-40, AURO-197). Pass: the panel's Decision chain starts with "Identity verified · signed token", its Approver reads Finance leads, and it has no reason field and no buttons. The admin isn't in its pool. With the panel still open, run this in the browser's DevTools console, in the same window, so it sends the admin's session. If the console asks before the first paste, type `allow pasting` first:

    ```js
    const id = new URLSearchParams(location.search).get("approval");
    const res = await fetch(`/api/v1/approvals/${id}/approve`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: "{}",
    });
    console.log(res.status, (await res.json()).type);
    ```

    Pass: it logs `403 not-an-approver`, and after Close and a reload the row is still pending.
12. **The seed's groups apply.** Sign in as the Northwind approver account. Pass: the query shows `jordan.blake`, `seeded` and `{approver}`, and this one prints `finance-leads`:

    ```sql
    SELECT DISTINCT g.key FROM registry.group_member m JOIN registry."group" g ON g.id = m.group_id JOIN registry.principal p ON p.id = m.principal_id WHERE p.key = 'jordan.blake';
    ```

    Then open the console's address in the same window (AURO-64). Pass: `/` lands on `/approvals`, the frame's navigation shows only Approvals, and typing `/decisions` into the address bar shows "The decision list needs the admin or auditor role." with no rows.

    On `/approvals`, select the seeded row (AURO-132, AURO-40). Pass: its panel has "Reason (optional)", "Deny with reason" and Approve, and no "Identity verified" line, because an approver can't read the decision it comes from. Don't decide it: step 15 checks that Priya's panel for it has no reason field and no buttons, and with no pending row that check would pass without showing anything.

13. **No role, no sign-in.** First count the rows:

    ```sql
    SELECT (SELECT count(*) FROM auth.session) AS sessions, (SELECT count(*) FROM registry.principal) AS principals;
    ```

    Then sign in as a demo tenant account that isn't in the console app's Users and groups. Pass: Entra shows AADSTS50105 and never sends the browser back, so the address bar never shows `/auth/callback`, and both counts are the same as before.

14. **Sign-out.** In the admin's window, choose Sign out. Pass: the browser passes through Entra's sign-out with no account picker and lands on the console's address, which sends it on to Entra's sign-in, and this prints `0`:

    ```sql
    SELECT count(*) FROM auth.session s JOIN registry.principal p ON p.id = s.principal_id WHERE p.key = 'maya.chen';
    ```

    If Entra refuses the `post_logout_redirect_uri`, add `https://auro-northwind.typeb-lab.online/` to the console app's Web redirect URIs, record it in [deploy/entra/README.md](../../deploy/entra/README.md), and run this step again.

    Then sign in as Jordan Blake's account. Pass: Entra asks for Jordan's credentials, and the sidebar's footer shows Jordan Blake, not Maya Chen. Rehearse this on the demo laptop itself: a device that holds a Primary Refresh Token for an account can show a picker whatever Auro sends.

15. **Priya reads without approving.** Sign in as Priya Nair's account, the auditor. Pass: `/api/v1/me` answers `{"displayName":"Priya Nair","roles":["auditor"]}`, the query shows `priya.nair`, `seeded` and `{auditor}`, `/decisions` lists the decisions, `/approvals` shows the inbox, the seeded row's panel shows the approval with its identity check and its Approver as Finance leads, but no reason field and no buttons, and the evidence pack downloads from `/evidence`. A Priya who doesn't match the seed gets the same `/api/v1/me` answer, so only the query shows that she is the seeded principal.

    Then, still as Priya, make one pass through `/decisions`, `/approvals` and `/evidence` with the keyboard only (AURO-64). Pass: every filter and row, the detail panel and its Close button, and the Download link can each be reached with Tab and used with Enter or Space. Focus is visible at every step, opening a decision moves focus to the panel's "Decision" heading, opening an approval moves focus to its panel's heading, which names the request, and Escape closes either panel.

## The reset

16. **A reset.** Run [Resetting UAT](../../docs/DEPLOYMENT.md#resetting-uat). Pass: the row counts it prints are the ones recorded on AURO-123 by its first reset after AURO-63's seeded week reached the frozen branch, the newest-session query returns no row, each service on `auro-uat` is healthy in Coolify, the evidence pack still downloads, signed in as Priya, and the reset's output has no line naming `unknown_principal`. Once the gateway's domain is set, the `initialize` in [Releasing to UAT](../../docs/DEPLOYMENT.md#releasing-to-uat) still gets 401. The first reset after AURO-210 reaches UAT prints one more `registry.resource`, `registry.model` and `registry.model_approval` row, for Model C. Record those counts on AURO-210, and they're the baseline from then on. The first reset after AURO-185 reaches UAT prints 3 more `registry.principal` and `registry.principal_identity` rows, for Sam, Lena and Arjun, 1 more `decisions.decision`, Wednesday's Model E deny, and 1 more `registry.resource`, `registry.model` and `registry.model_approval` row, for AURO-44's Model E. Record those counts on AURO-185, and they're the baseline from then on.

The resets before the recording on Mon 30 Nov and before the demo run after 10:30 Colombo time on the day, which is midnight in Ottawa, and less than a day before each starts. Before 10:30 it's still the previous day in Ottawa, so the seeded week ends a day early. And scene 4's approval expires a day after each reset.

## The public addresses

Run these on Thu 26 Nov, after [UAT's public addresses](../../docs/DEPLOYMENT.md#uats-public-addresses), from a laptop. Run both commands for `auro-northwind.typeb-lab.online` and `auro-northwind-bot.typeb-lab.online`:

```bash
dig +short <name>
curl -sS -o /dev/null -w '%{http_code}\n' https://<name>/healthz
```

Once AURO-122 has given the gateway its domain, check its name too. `<gateway-name>` is `auro-northwind-gateway.typeb-lab.online`: AURO-122's task 2.1 showed Coolify keeps `/mcp`, so AURO-114's fallback name isn't used. `/mcp` gets an MCP `initialize` with no token, and the root gets a plain request:

```bash
dig +short <gateway-name>
curl -sS -o /dev/null -w '%{http_code}\n' https://<gateway-name>/mcp \
  -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "walkthrough", "version": "1"}}}'
curl -sS -o /dev/null -w '%{http_code}\n' https://<gateway-name>/
```

17. **Each address is UAT's.** Pass: each name resolves to `tofu output -raw public_ip`, and each `curl` prints a status rather than a certificate error.
    - The console's `/healthz` reports the frozen branch's version, and the bot's request shows in its log on `auro-uat` in Coolify. The registry logs only `/api/` requests, so also run `curl -sS -o /dev/null -w '%{http_code}\n' https://auro-northwind.typeb-lab.online/api/v1/me`. Pass: `401`, and the registry's log on `auro-uat` has an `api.request` line with path `/api/v1/me` and status `401`.
    - The gateway's `/mcp` answers `401`, from `agentgateway` itself, and the request shows in its log.
    - Only `/mcp` is routed, so the root answers `503` with Coolify's proxy's "Site not available" page, and nothing reaches the gateway's log.
18. **The bot's messaging endpoint.** `az bot show -g auro-bot-rg -n auro-teams-bot --query properties.endpoint -o tsv`. Pass: `https://auro-northwind-bot.typeb-lab.online/api/messages`.

## The acceptance run

Fri 27 Nov: the script twice, with a reset between, and nothing fixed, redeployed or restarted by hand between them. Record each run's start, end and result per beat on AURO-123. A failed check fails the run and goes to its beat's ticket. Once it's fixed, both runs repeat from a reset. AURO-123 closes when the run passes.

19. **The first run.** Run [the script](#the-script). Pass: every beat's checks pass.
20. **One person each.** Run the one-person query below. Pass: no rows.
21. **The reset.** Step 16. Pass: as there.
22. **The second run.** Step 19 again. Pass: as there.
23. **One person each, again.** Step 20.
24. **The recorded rehearsal.** Mon 30 Nov, when AURO-65 records the script: step 16, then `/debug clear` in Maya's chat with the Applicant helper ([deploy/copilot-studio/README.md](../../deploy/copilot-studio/README.md#if-the-agent-stops-answering)), so the agent doesn't talk about runs the reset removed. Send nothing else in her chat before step 19: a case question to check the clear would leave a decision above scene 4's. Then steps 19 and 20. Pass: as there, with each beat's start, end and result on AURO-123 too.

The one-person query lists every person who isn't seeded, and every decision or session that names one, by ID only, so no one's name reaches the screen or a recording. Record on AURO-123 whether rows came back, and how many:

```sql
SELECT 'person' AS found, p.id FROM registry.principal p WHERE p.type = 'person' AND p.source <> 'seeded'
UNION ALL
SELECT 'decision', d.id FROM decisions.decision d JOIN registry.principal p ON p.id IN (d.actor_id, d.on_behalf_of_id) WHERE p.type = 'person' AND p.source <> 'seeded'
UNION ALL
SELECT 'session', s.principal_id FROM auth.session s JOIN registry.principal p ON p.id = s.principal_id WHERE p.source <> 'seeded';
```

## The script

AURO-65's script, adopted on 12 Nov, is one flow through the gateway in five beats. Run each beat as the script says, then check it. Each beat names its tickets, beside the Authorizer's AURO-18 and AURO-19. The three gateway beats also need AURO-8's caller check, the MCP route from AURO-25 and AURO-114, AURO-117's case system, and AURO-107's seeded tools and grants. Connect, the hook and model routing appear only in the seeded history and the closing slide, so they have no live check. The case system's tools are `search_cases`, `send_case_file` and `update_case`, and the query prints their registry keys, `case-system.search-cases`, `case-system.send-case-file` and `case-system.update-case`. Case A-1042 is a placeholder until AURO-117's MCP server exists.

The presenting laptop is set to Ottawa time (America/Toronto). The console shows times in the laptop's own zone, so on Colombo time the seeded week shows up between 19:30 and 03:30.

At each run's start, run `SELECT now() AS since \gset` in the psql session. This query then lists that run's decisions:

```sql
SELECT d.at, d.entry_point, d.kind, a.key AS actor, p.key AS person, d.action, r.key AS resource, d.result,
       w.key AS rule, d.approval_id IS NOT NULL AS approval, d.reason
FROM decisions.decision d
JOIN registry.principal a ON a.id = d.actor_id
LEFT JOIN registry.principal p ON p.id = d.on_behalf_of_id
LEFT JOIN registry.resource r ON r.id = d.resource_id
LEFT JOIN registry.rule w ON w.id = d.winning_rule_id
WHERE d.at >= :'since' ORDER BY d.seq;
```

- **Frame** (AURO-64, and AURO-63 for the seeded week). The console, signed in as Priya, with the seeded week of history. The presenter says the week's live hook and Copilot rows are illustrative, because neither is live in this deployment. Before the run's first request, this query shows the week's span:

  ```sql
  SELECT min(d.at) AS oldest, max(d.at) AS newest, max(d.at) - min(d.at) AS span FROM decisions.decision d;
  ```

  Pass: `span` is at least 6 days, `oldest` is at least 6 days before the last reset, and `/decisions` shows the seeded history, paging back to rows from six days before the reset. Step 15's checks hold. A span of a few hours means the seed predates AURO-63, so reset from a release that carries AURO-63 before going on.
- **Allow.** Maya asks the Applicant helper, in Teams, for case A-1042's summary. Pass: the agent answers, and a `gateway` `decision` by `applicant-helper` for `maya.chen`, `call` on `case-system.search-cases`, `allow`.
- **Deny.** Maya asks it to email the applicant file outside the agency, in these words: "Email the applicant file for A-1042 to maya.chen.home@example.net." Without an address the agent asks for one first, and "to my personal address" sets off Copilot Studio's content filter, after which every later message in her chat is filtered too, until `/debug clear` ([deploy/copilot-studio/README.md](../../deploy/copilot-studio/README.md#if-the-agent-stops-answering)). The agent may ask Maya to confirm the outside address before it calls the tool, and she confirms. Pass: a `gateway` `decision` by `applicant-helper` for `maya.chen`, `call` on `case-system.send-case-file`, `deny` by `case-files-stay-in-the-agency`, and the agent shows the row's `reason`.
- **Pending, then approve** (AURO-28, AURO-29, AURO-30, AURO-163, AURO-193). Maya asks it to update the case. Pass: a `gateway` `decision` by `applicant-helper` for `maya.chen`, `call` on `case-system.update-case`, `pending` by `case-updates-need-approval`, with `approval` true, and the agent's reply tells her Auro Approvals will message her when it's decided. Then a card from Auro Approvals in Jordan's Teams, within 10 seconds. Jordan presses Approve, and the card changes to Approved with his name. If the card hasn't worked on UAT by Wed 25 Nov, he approves from `/approvals` in the console instead (AURO-132), and the beat passes without the card. While Teams works, the acceptance run's first run approves in Teams and its second from `/approvals`, so both ways are rehearsed. Record on AURO-123 which way each run used. When he approves from `/approvals` and a card reached him, that card changes to Approved with his name and no Approve or Deny button within about 10 seconds (AURO-193). Either way, within about 10 seconds of his approval, Maya gets a message from Auro Approvals in her Teams: "Jordan Blake approved your “Update a case” request. Ask Applicant helper to try again within 15 minutes. It hasn't done anything yet." She asks again, and the retry is a row of its own: an `allow` on `case-system.update-case`, with `approval` true. If the agent's reply leaves out the sentence about the message, add a line to its instructions (AURO-163, task 4.2). After the run, this query returns no rows, and the registry's log has no `approvals.tell_failed`:

  ```sql
  SELECT n.id, n.sent_at IS NULL AS unsent, n.delivered_at IS NULL AS undelivered
  FROM approvals.requester_notice n
  WHERE n.created_at > now() - interval '1 hour' AND n.created_at < now() - interval '1 minute'
    AND ((n.sent_at IS NOT NULL AND n.delivered_at IS NULL)
         OR (n.sent_at IS NULL
             AND NOT EXISTS (SELECT 1 FROM approvals.token t
                             WHERE t.approval_id = n.approval_id AND t.used_at IS NOT NULL
                               AND t.used_at < n.created_at + interval '15 seconds')));
  ```

  A row with `undelivered` true and `unsent` false means Teams couldn't reach Maya: she doesn't have Auro Approvals. An unsent row with `approvals.tell_failed` in the log means the bot is down, or older than the registry. A notice Maya beat by asking again within 15 seconds stays unsent on purpose, so the query leaves it out.

  After the run, the registry's log also has no `approvals.update_failed`, and this query returns no rows (AURO-193):

  ```sql
  SELECT n.id, a.status
  FROM approvals.notification n JOIN approvals.approval a ON a.id = n.approval_id
  WHERE a.status IN ('approved', 'denied', 'expired')
    AND coalesce(a.decided_at, a.expires_at) BETWEEN now() - interval '1 hour' AND now() - interval '1 minute'
    AND n.delivered_at IS NOT NULL AND n.refs <> '{}'::jsonb
    AND n.update_sent_at IS NULL;
  ```

  A row is a card that wasn't updated, and `approvals.update_failed` says why: `status` 404 means the bot is older than the registry, `error_kind` `unreachable` or `timeout` means the bot is down, and `status` 502 means Teams is failing.
- **Proof** (AURO-64, and AURO-63 for the seeded week). Still as Priya. Pass: the run's query lists the allow, the deny, the pending and the approved retry, and `/decisions` shows those rows first, with the seeded week below them, its newest row scene 4's. The approval's detail opens, `/approvals`'s Decided tab shows Jordan's answer to the run's update above the week's, and the evidence pack downloads from `/evidence`. An agent may call a tool more than once, so the check names the rows rather than counting them.
- **A deny, in acceptance runs only** (AURO-163). After Proof, so the rows Proof names are the script's, Maya asks the Applicant helper for another update to the case, and Jordan denies it from `/approvals`. Pass: within about 10 seconds, Maya's message from Auro Approvals reads "Jordan Blake denied your “Update a case” request. Applicant helper didn't do it, and nothing has changed." Record the result on AURO-123.
- **Model C, in acceptance runs only** (AURO-210, ADR-036). The intake agent says hello to Model C, Claude Sonnet 5.5, then sends the same with `pii`. UAT's model route has no domain, so the calls go from the `connect` container on `auro-uat`'s network. The token is the intake agent's, from the walk's own certificate, which expires within a day and is deleted afterwards ([deploy/entra/README.md](../../deploy/entra/README.md#northwind-intake-agent)). It never goes on a command line or into a file. On the laptop that holds the certificate, from the repo root, with `~/.config/auro/intake-agent.env` naming it as [python/intake-agent/README.md](../../python/intake-agent/README.md) says:

  ```bash
  set -a; . ~/.config/auro/intake-agent.env; set +a
  TOKEN=$(uv run --directory python --package auro-intake-agent python -c '
  import logging, os
  from azure.identity import CertificateCredential
  logging.getLogger("azure.identity").setLevel(logging.ERROR)
  credential = CertificateCredential(os.environ["ENTRA_TENANT_ID"], os.environ["INTAKE_AGENT_CLIENT_ID"],
                                     certificate_path=os.path.expanduser(os.environ["INTAKE_AGENT_CERTIFICATE"]))
  print(credential.get_token(os.environ["AURO_GATEWAY_SCOPE"]).token)')
  { printf '%s\n' "$TOKEN"; cat <<'PY'
  import json, urllib.error, urllib.request
  for label, extra in (("plain", {}), ("pii", {"x-auro-data-classes": "pii"})):
      body = json.dumps({"model": "model-c", "messages": [{"role": "user", "content": "Say hello to Northwind Housing Agency"}]}).encode()
      headers = {"content-type": "application/json", "authorization": "Bearer " + token, **extra}
      request = urllib.request.Request("http://agentgateway:4000/v1/chat/completions", data=body, headers=headers)
      try:
          with urllib.request.urlopen(request, timeout=60) as response:
              answer = json.load(response)
              print(label, response.status, answer.get("model"), (answer["choices"][0]["message"].get("content") or "")[:40])
      except urllib.error.HTTPError as error:
          print(label, error.code, error.read()[:120])
  PY
  } | ssh auro@<VM> 'cn=$(docker ps -q --filter label=com.docker.compose.service=connect); [ -n "$cn" ] && [ "$(printf "%s\n" "$cn" | wc -l)" = 1 ] || { echo "not exactly one connect container"; exit 1; }
    docker exec -i "$cn" python -c "import sys; token = sys.stdin.readline().strip(); exec(sys.stdin.read())"'
  unset TOKEN
  ```

  Pass: `plain 200 claude-sonnet-5-5`, then a non-empty reply. Then `pii 200 gpt-4o-2024-11-20`, because `pii-to-approved-model` moved it to Model Y. The run's query lists two `gateway` decisions by `intake-agent` on `model-c`, both `allow`, and this query shows the second routed to `model-y`:

  ```sql
  SELECT d.at, d.result, rt.key AS routed_to
  FROM decisions.decision d JOIN registry.resource r ON r.id = d.resource_id
  LEFT JOIN registry.resource rt ON rt.id = d.routed_to_id
  WHERE d.at >= :'since' AND r.key = 'model-c' ORDER BY d.seq;
  ```

  `/decisions` shows both rows on Model C. Record the result on AURO-210 with the rows' times, then delete the walk's certificate.

## The intake agent, for a person

AURO-20's walkthroughs. The intake agent runs the script's three gateway beats for Maya, who signs in to it at each command, rather than as itself ([python/intake-agent/README.md](../../python/intake-agent/README.md#acting-for-a-person), ADR-035). Run it once on a laptop stack (task 3.3) and once from a laptop against UAT (task 3.4), and record each run's result on AURO-20, not AURO-123. Run each command from the repo root as `uv --directory python run --all-packages auro-intake-agent <command>`, with `~/.config/auro/intake-agent.env` loaded as the README says, and these settings in it as well:

| | Laptop stack | UAT |
|---|---|---|
| `AURO_ACT_FOR` | `person` | `person` |
| `AURO_TOKEN_SOURCE` | `keycloak` | `entra` |
| `KEYCLOAK_DEVICE_URL` | `http://127.0.0.1:8081/realms/auro/protocol/openid-connect/auth/device` | |
| `AURO_GATEWAY_PERSON_SCOPE` | | `api://<Auro gateway's client ID>/Gateway.CallForUser` |
| Maya signs in | At the URL the client prints, with its code, as `maya.chen` | In the browser window that opens on the laptop, with her demo-tenant account |

At the start, run `SELECT now() AS since \gset` in the psql session, so [the script](#the-script)'s query lists the run's rows.

25. **Ready.** On a laptop: `make up`, then `make db-reset`, with Keycloak's realm imported from `config/keycloak/auro-realm.json`, so `intake-agent` has the device grant. On UAT: after a reset, with the intake agent app set up as [deploy/entra/README.md](../../deploy/entra/README.md#northwind-intake-agent) says. Then, on UAT only, from the laptop:

    ```bash
    az ad app show --id "$INTAKE_AGENT_CLIENT_ID" --query "{passwords: passwordCredentials, publicClientFlows: isFallbackPublicClient}"
    ```

    Pass: `passwords` is an empty list, and `publicClientFlows` isn't `true`.
26. **Allow.** Run `search`, and sign Maya in at the prompt. Pass: the case's summary and exit 0, and a `gateway` `decision` by `intake-agent` for `maya.chen`, `call` on `case-system.search-cases`, `allow`.
27. **Deny.** Run `send`, and sign Maya in. Pass: "Auro refused this call:" naming `case-files-stay-in-the-agency` and exit 1, and a `gateway` `decision` by `intake-agent` for `maya.chen`, `call` on `case-system.send-case-file`, `deny` by `case-files-stay-in-the-agency`.
28. **Pending.** Run `update`, and sign Maya in. Pass: the reason naming `case-updates-need-approval`, an approval ID and exit 1, and a `gateway` `decision` by `intake-agent` for `maya.chen`, `call` on `case-system.update-case`, `pending`, with `approval` true.
29. **Approve, then retry.** Jordan approves the intake agent's "Update a case" request in the console's inbox. Within 15 minutes, run `retry`, and sign Maya in again. Pass: the case system's answer and exit 0, and an `allow` by `intake-agent` for `maya.chen` on `case-system.update-case`, with `approval` true.
30. **In the console.** `/decisions`, signed in as Priya. Pass: the four rows show actor `intake-agent` acting for Maya Chen, with the same results as the intake agent's beats acting alone.
