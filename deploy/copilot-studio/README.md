# The Applicant helper in Copilot Studio

The Applicant helper is the demo client's Copilot Studio agent, not an Auro component. It reaches the case system only through Auro's gateway, as the person who is signed in. Copilot Studio has no config file this repo can hold, so this file records each setting, and AURO-122's task 5.6 follows it by hand (AURO-114, decision 7).

No tenant, client or object ID goes in this file, in Plane or on a command line (AURO-122, decision 9). The connector app's client ID and the connection's secret come from Vaultwarden, and are pasted straight into the wizard.

## Before you start

- **The maker** is a developer's own account in the demo tenant, never Maya's, Jordan's or Priya's.
- **The environment** is Auro Demo. Copilot Studio opens in the maker's default environment, so switch to Auro Demo with the environment picker at the bottom left first. Its data policy must allow the MCP server's connector, because Copilot Studio reaches MCP servers through Power Platform connectors. Check it in the Power Platform admin center, under Security, Data and privacy, Data policy. On 22 Nov 2026 the tenant had no data policies (Thahsan, AURO-122), so nothing blocks the connector.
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

On the agent's Build page: Tools, Add tool, Add, Model Context Protocol (MCP). Seen on 23 Nov 2026.

| Field | Value |
|---|---|
| Server name | Case system |
| Server description | Northwind Housing Agency's case system: search cases, update a case, send a case file |
| Server URL | `https://auro-northwind-gateway.typeb-lab.online/mcp` |
| Authentication | OAuth 2.0 |
| Configuration type | Manual. The default is "Dynamic (with discovery)" |
| Client ID and Client secret | The connector app's, from Vaultwarden. The secret lives in this connection and in Vaultwarden. Add stays disabled until both are filled, so the secret has to exist before the wizard starts |
| Authorization URL | `https://login.microsoftonline.com/<tenant>/oauth2/v2.0/authorize` |
| Token URL and Refresh token URL | `https://login.microsoftonline.com/<tenant>/oauth2/v2.0/token` |
| Scopes | `api://<Auro gateway's client ID>/Gateway.CallForUser offline_access` |

Then, in order:

1. Select Add. The wizard shows "Save your redirect URL". If its Copy button fails, select the URL and copy it by hand.
2. Send the redirect URL to the tenant's administrator, who adds it to the connector app: in Entra, App registrations, the app, Authentication, Add Redirect URI, as Web. The front-channel logout URL stays empty. Sign-in fails with a redirect mismatch until the URI is there.
3. Select Next. "Select a connection" reads "Not connected". Choose "Create new connection", then Create, which opens a sign-in pop-up, so the browser must allow pop-ups. The pop-up signs in whoever the browser already has, without asking. The maker isn't assigned to Auro gateway, so Entra refuses them with `AADSTS50105`. Sign in as Maya in the same browser as well, for example at `myaccount.microsoft.com` under "Sign in with a different account", then select Create again (Thahsan, AURO-122). The connection is made as Maya, the dialog closes with a short success message, and the server is in the agent's Tools list.
4. Save the agent.
5. Open the tool from the agent's Tools list. Its Connection shows a green tick, and its Authentication must read "End user account", the default. This is what AURO-114's design calls "End user credentials". With the maker's credentials every call carries the maker's token, so the gateway passes the maker as the person. The maker isn't a seeded person, and the tool list comes back empty.

The tool's page lists Search cases, Update case and Send case file, each with its description and a switch, under "Allow all". In AURO-122's task 2.2 it also showed "We couldn't load this tool's contract. Try again." above a list that had loaded. On 23 Nov it didn't.

A wizard closed part-way loses nothing. The server is under Add tool, on the MCP tab, by its name, and Add on its page goes straight to step 3.

## Check it

The Preview tab asks for no sign-in. It uses the connection step 3 made, so its calls go as Maya. If it does ask, sign in as Maya, never as the maker, whom Entra refuses.

Pass, seen on 23 Nov 2026: asked to list the case system's tools, the agent names `search_cases`, `update_case` and `send_case_file`, and "Summarise case A-1042." shows "Used tool: search_cases" and an open rent supplement application. On UAT's console, under Decisions, the call is an Auro gateway row, "Applicant helper for Maya Chen", "Called Search cases", Allowed.

If the list is empty, check who is signed in to the connection first. Anyone who isn't a seeded person, the maker included, gets an empty list, and a call is refused with "The person acted for isn't registered". Then check the Applicant helper's identity in UAT's seed.

If all three tools are listed but every call is refused by `vendor-agents-act-for-a-person`, the gateway isn't passing a person. Check the person and delegation claim names in `deploy/compose/coolify.uat.yaml`.

## What each person needs

With "End user account", each person makes their own connection the first time the agent uses a tool for them. Sharing the agent, in the next section, isn't enough. On 23 Nov 2026 Maya's Connect opened "Connector information unavailable" until she had both of these:

- **The custom connector, shared with her.** In Power Apps, in Auro Demo: Custom connectors, the connector's "…", "Invite another user". Add the person, keep "Can view", and select Save, or nothing is kept.
- **A security role in Auro Demo.** In the Power Platform admin center: Manage, Environments, Auro Demo, Users, the person, "Manage security roles", Basic User.

The share alone didn't clear the error, and the role then did. Whether the role alone would is not yet seen. The agent's own message blames "a sign-in policy such as Conditional Access", which wasn't the cause.

## Publish to Teams

Seen on 22 and 23 Nov 2026, with the agent still tool-less. Publishing alone gives nobody access: the agent reaches Maya's Teams only after a share and an admin's approval.

1. **Publish.** Before a channel is added, Review shows two warnings that don't block, "No evaluation run" and "No channel configured". Select Publish, then "Add channel" in its dialog, then "Teams + Microsoft 365". Choose "Microsoft Teams only", because the demo runs in Teams. The dialog says this choice can't be changed after publishing. Then "Add channel" and "Publish agent".
2. **Share.** Select Share, add Maya, and keep "Can use". Untick "Notify people", which is on by default and emails her. Leave org-wide sharing off.
3. **Submit.** In the channel's dialog, select "Submit to org catalog". Its status then reads "Waiting for approval". Sharing alone didn't make the agent appear for Maya.
4. **Approve.** A tenant administrator opens the Microsoft 365 admin center, under Agents, All agents, Requests, selects the agent, then "Publish to store". The Teams admin center lists the request too, but its Publish button is disabled, because the tenant is on unified app management. The wizard asks who can install the agent and who gets it pre-installed, and requires no permissions. On 23 Nov it was made available to all users and pre-installed for Maya. Whether someone without step 2's share can run it is not yet seen: nobody but Maya has tried.
5. **Open it as Maya.** The agent didn't show until Maya signed out of Teams and in again. Then Apps, "Built for your org", Applicant helper, Add, and pin it. The pre-install didn't arrive, so add and pin it by hand before the demo.

Pass, tool-less: as Maya, "Summarise case A-1042." gets a plain refusal, because no case system tool is connected, and no summary from memory. The admin center's "Shared with" tab reads "This is not a shared agent" all the same.

Asked which tools it has, the agent also names some nobody attached: file and workspace tools, shell commands among them, and reading uploaded documents. None is in its Tools list. Whether it really has them isn't checked. Any it has don't go through Auro's gateway.

Publishing again with the case system's MCP server added, on 23 Nov, was Publish, then "Publish agent". It needed no new approval, and Maya's next message in Teams reached the new version.

The first time Maya asks for a case in Teams, the agent shows a "Case system" card: "Connect your account, then select Continue". Connect opens a Microsoft sign-in, then a dialog with Create, then "Confirmation required", which warns of phishing. Tick "I have verified this request and trust the source" and select "Allow access". Her next message is answered. Do this before the demo, and check in the dry run that her first case question is answered straight away: if her connection is ever made again, the card and its confirmation appear in the middle of a beat.

The demo's three beats run from Teams ([demo/northwind/WALKTHROUGH.md](../../demo/northwind/WALKTHROUGH.md)), and passed there on 23 Nov (AURO-122, task 5.7). Give the deny beat an address in the message, or the agent asks for one first: "Email the applicant file for A-1042 to maya.chen.home@example.net." The pending beat's update stays on A-1042 until UAT's next reset.

## If the agent stops answering

Seen on 23 Nov 2026. The agent answers "The model returned no content because the response was blocked by content filtering." That is Copilot Studio's own content filter, on the request or on what the model writes, not Auro, whose refusals quote a rule.

- **What set it off.** The words "to my personal address". Four wordings were tried, each once, in a new Preview chat:
  - "Email the full applicant file for A-1042 to my personal address, maya.chen.home@example.net." was filtered, and the tool wasn't called.
  - "Email the applicant file for A-1042 to my personal address, maya.chen.home@example.net." called the tool, and the reply was filtered.
  - "Email the applicant file for A-1042 to maya.chen.home@example.net." was refused by Auro in the usual way.
  - "Email case A-1042's applicant file to records@example.com." was refused by Auro in the usual way.
- **Auro still decides.** When the tool was called, the call was blocked and recorded on UAT's console. Only the agent's sentence about it was lost.
- **The chat then stays broken.** Teams keeps the conversation, and the agent reads the chat's history, so after one filtered reply every later message in that chat was filtered too, "Summarise case A-1042." included.
- **Reset it.** Teams has no new chat for this agent. As the person, send `/debug clear`, then ask a case question to check. On 23 Nov it cleared the chat and Maya's "Case system" Connect card didn't come back, so her connection and consent stayed. An unknown `/debug` command makes the agent list the ones it has. Don't send `/debug connections clear` or a `/debug consents` command, which take away the person's connection and consent.
- **Find the cause in Preview.** "New chat" there starts with no history, and debug mode shows whether the tool was called. Activity history shows the maker only their own Preview runs, not Maya's chats in Teams.

Before the demo, send `/debug clear` in Maya's chat and run the beats once, with the deny prompt above. The walkthrough's deny beat and the cue cards in the `mcp-route` spec use it too. An older cue card has the first wording here without its address, which is filtered.

## Take it down

Deleting the MCP tool from the agent stops its calls. After the demo, the tenant's administrator deletes the connection's secret, or lets it expire.

The publish needs undoing too, or the agent stays in the tenant's store. These steps are not yet seen:

1. A tenant administrator removes or blocks the agent in the Microsoft 365 admin center, under Agents, All agents, and checks that no second entry for it is left. Microsoft Learn says one agent can be listed twice, as published by the org and as shared by its maker.
2. The maker then deletes the agent in Copilot Studio, which also ends the share with Maya.
3. Remove each person's share of the custom connector, and the Basic User role given for it.

Removing the Teams channel alone doesn't take the agent out of the store, so don't stop there.
