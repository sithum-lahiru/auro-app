# The Applicant helper in Copilot Studio

The Applicant helper is the demo client's Copilot Studio agent, not an Auro component. It reaches the case system only through Auro's gateway, as the person who is signed in. Copilot Studio has no config file this repo can hold, so this file records each setting, and AURO-122's task 5.6 follows it by hand (AURO-114, decision 7).

No tenant, client or object ID goes in this file, in Plane or on a command line (AURO-122, decision 9). The connector app's client ID and the connection's secret come from Vaultwarden, and are pasted straight into the wizard.

## Before you start

- **The maker** is a developer's own account in the demo tenant, never Maya's, Jordan's or Priya's.
- **The environment** is Auro Demo. Its data policy must allow the MCP server's connector, because Copilot Studio reaches MCP servers through Power Platform connectors. Check it in the Power Platform admin center, under Security, Data and privacy, Data policy. That place is not yet seen, so task 5.6 corrects it if it differs.
- **The connector app** exists in the demo tenant, with `Gateway.CallForUser` and `offline_access` consented ([deploy/entra/README.md](../entra/README.md#applicant-helpers-connector-app)).
- **UAT's gateway** answers on `/mcp` (AURO-122, task 5.3).

## The agent

Made from Agents, New agent. It runs on the Microsoft Copilot harness, whose screens differ from Microsoft Learn's steps for the standard harness. Its client works with the gateway's stateless MCP listener (AURO-122, task 2.2, 19 Nov 2026).

| Setting | Value |
|---|---|
| Name | Applicant helper |
| Model | Auto |
| Tools | Only the case system, below. Remove Work IQ, which a new agent starts with |
| Knowledge | None. Remove "Search all websites", which a new agent starts with |
| Memory | Off |

Its instructions:

> You are the Applicant helper for caseworkers at Northwind Housing Agency. You help them find, summarise and update cases, and send case files, using only the case system's tools.
>
> Answer questions about a case only from what the case system's tools return. Never answer about a case from memory, from general knowledge or from the web. If no tool can do what was asked, say so plainly.
>
> When a tool refuses a request, or says it needs approval, tell the person the reason exactly as the tool gave it. Do not rephrase it, do not try another way to do the same thing, and do not retry until the person asks again.
>
> Keep answers short and factual. Refer to a case by its number, such as A-1042.

The third paragraph is for the demo's deny and pending beats, where the agent must show the rule's reason.

## The case system's MCP server

On the agent's Build page: Tools, Add tool, Add, Model Context Protocol (MCP).

| Field | Value |
|---|---|
| Server name | Case system |
| Server description | Northwind Housing Agency's case system: search cases, update a case, send a case file |
| Server URL | `https://auro-northwind-gateway.typeb-lab.online/mcp` |
| Authentication | OAuth 2.0 |
| Configuration type | Manual |
| Client ID and Client secret | The connector app's, from Vaultwarden. The secret lives in this connection and in Vaultwarden |
| Authorization URL | `https://login.microsoftonline.com/<tenant>/oauth2/v2.0/authorize` |
| Token URL and Refresh token URL | `https://login.microsoftonline.com/<tenant>/oauth2/v2.0/token` |
| Scopes | `api://<Auro gateway's client ID>/Gateway.CallForUser offline_access` |

Then, in order:

1. Select Add. The wizard shows a callback URL.
2. Send the callback URL to the tenant's administrator, who adds it to the connector app as a Web redirect URI. Sign-in fails with a redirect mismatch until it's there.
3. The wizard's next step is "Select a connection". Choose "Create new connection", then Create. With OAuth this is not yet seen. Microsoft Learn says Create opens a sign-in window for the maker. The maker isn't assigned to Auro gateway, so Entra should refuse that sign-in with `AADSTS50105`. If it does, stop and ask the tech lead who signs in here, and record the answer in this step.
4. Select Add, which adds the server to the agent, and save the agent.
5. Open the tool from the agent's Tools list. Its Authentication must read "End user account", the default. This is what AURO-114's design calls "End user credentials". With the maker's credentials every call carries the maker's token, so the gateway passes the maker as the person. The maker isn't a seeded person, and the tool list comes back empty.

The tool's page lists the server's tools, each with its description and a switch. It may also show "We couldn't load this tool's contract. Try again." above a list that has loaded, as it did in AURO-122's task 2.2.

Steps 1 and 2, and step 3's sign-in, are from Microsoft Learn's page, not yet seen: task 2.2 ran with Authentication "None", which shows no callback URL and asks for no sign-in.

## Check it

In the Preview tab, sign in to the connection as Maya, never as the maker. The maker isn't assigned to Auro gateway and isn't a seeded person, so Entra or the gateway refuses them. This sign-in is not yet seen: task 2.2's Preview asked for none.

Pass: asked to list the case system's tools, the agent names `search_cases`, `update_case` and `send_case_file`, and "Summarise case A-1042." gets an answer, an open rent supplement application. On UAT's console, the call is a `gateway` decision by `applicant-helper` for `maya.chen`.

If the list is empty, check who is signed in to the connection first. Anyone who isn't a seeded person, the maker included, gets an empty list, and a call is refused with "The person acted for isn't registered". Then check the Applicant helper's identity in UAT's seed.

If all three tools are listed but every call is refused by `vendor-agents-act-for-a-person`, the gateway isn't passing a person. Check the person and delegation claim names in `deploy/compose/coolify.uat.yaml`.

## Publish to Teams

Publish the agent, then add Microsoft Teams under Channels, and open it in Teams as Maya. These steps are not yet seen, so task 5.6 corrects them as it goes. The demo's three beats run from there ([demo/northwind/WALKTHROUGH.md](../../demo/northwind/WALKTHROUGH.md)).

## Take it down

Deleting the MCP tool from the agent stops its calls. After the demo, the tenant's administrator deletes the connection's secret, or lets it expire.
