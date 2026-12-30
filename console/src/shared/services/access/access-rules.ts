import type { Role } from "../../api/model";
import { grantNames, readGrant } from "../../utils/grants";
import {
  type AccessChange,
  AccessError,
  type AccessItem,
  type AccessRequest,
  type AccessState,
  type Actor,
  type HistoryKind,
  type ServerDraft,
  type Tool,
} from "./access-types";

/** Admins and approvers can change access. Auditors only read. */
export function canChangeAccess(roles: Role[]) {
  return roles.includes("admin") || roles.includes("approver");
}

/** Whether this person can decide this request now: it was sent to them, and it's still open. */
export function canDecideRequest(request: AccessRequest, actor: Actor, now: Date) {
  return (
    canChangeAccess(actor.roles) &&
    request.status === "waiting" &&
    Date.parse(request.expiresAt) > now.getTime() &&
    request.askedOf.includes(actor.name)
  );
}

/**
 * Makes one change and returns the new state, or throws an AccessError saying
 * why not. It never edits the state it's given. The Go API will own these rules
 * and enforce them; here they only make the demo behave.
 */
export function applyChange(
  state: AccessState,
  change: AccessChange,
  actor: Actor,
  now: Date,
): AccessState {
  if (!canChangeAccess(actor.roles)) {
    throw new AccessError(
      "You can't make changes",
      "Your role can read access, but not change it. Ask an admin to make this change.",
    );
  }
  const log = (kind: HistoryKind, what: string, why?: string) => ({
    kind,
    what,
    who: actor.name,
    at: now.toISOString(),
    ...(why?.trim() ? { why: why.trim() } : {}),
  });

  switch (change.type) {
    case "approve": {
      const items = change.ids.map((id) => itemOf(state, id));
      for (const item of items) {
        const wasRejected = item.status === "blocked" && !item.owner;
        if (item.status !== "new" && !wasRejected) {
          throw new AccessError(
            `${item.name} is already reviewed`,
            "Its audit log says who decided, and when.",
          );
        }
        if (!change.owners[item.id])
          throw new AccessError(
            `${item.name} needs an owner`,
            "Choose the person who answers for what it does.",
          );
      }
      // Several approved at once start with nothing, so nobody grants tools unread.
      const grants = items.length === 1 ? change.grants : [];
      return updateItems(state, change.ids, (item) => ({
        ...item,
        status: "active",
        owner: change.owners[item.id],
        ownerHasLeft: false,
        lastReviewed: now.toISOString(),
        grants,
        history: [
          log(
            "allowed",
            grants.length ? `Approved, with ${grantNames(grants)}` : "Approved",
            change.note,
          ),
          ...item.history,
        ],
      }));
    }

    case "stop": {
      if (!change.reason.trim())
        throw new AccessError(
          "Give a reason",
          "It's kept in the audit log, so others can see why this was blocked.",
        );
      for (const id of change.ids) {
        const item = itemOf(state, id);
        if (item.status === "blocked")
          throw new AccessError(
            `${item.name} is already blocked`,
            "Its audit log says who blocked it, and why.",
          );
      }
      return updateItems(state, change.ids, (item) => ({
        ...item,
        status: "blocked",
        history: [
          log("refused", item.status === "new" ? "Rejected" : "Blocked", change.reason),
          ...item.history,
        ],
      }));
    }

    case "unblock": {
      const item = itemOf(state, change.id);
      if (item.status !== "blocked")
        throw new AccessError(
          `${item.name} isn't blocked`,
          "Its audit log says what changed, and who changed it.",
        );
      if (!item.owner)
        throw new AccessError(
          `${item.name} needs an owner`,
          "It was rejected before it had one. Approve it instead, and choose an owner there.",
        );
      return updateItems(state, [item.id], () => ({
        ...item,
        status: "active",
        history: [log("allowed", "Unblocked", change.note), ...item.history],
      }));
    }

    case "set-grants": {
      const item = activeItemOf(state, change.id);
      const added = change.grants.filter((grant) => !item.grants.includes(grant));
      const removed = item.grants.filter((grant) => !change.grants.includes(grant));
      if (added.length === 0 && removed.length === 0) return state;
      const parts = [
        added.length ? `allowed ${grantNames(added)}` : "",
        removed.length ? `removed ${grantNames(removed)}` : "",
      ].filter(Boolean);
      return updateItems(state, [item.id], () => ({
        ...item,
        grants: [...change.grants],
        history: [log("changed", `Access changed: ${parts.join("; ")}`), ...item.history],
      }));
    }

    case "set-owner": {
      const item = activeItemOf(state, change.id);
      if (!change.owner)
        throw new AccessError("Choose an owner", "Someone has to answer for what it does.");
      if (change.owner === item.owner) return state;
      return updateItems(state, [item.id], () => ({
        ...item,
        owner: change.owner,
        ownerHasLeft: false,
        history: [
          log("changed", `Owner changed: ${item.owner ?? "nobody"} to ${change.owner}`),
          ...item.history,
        ],
      }));
    }

    case "decide": {
      const request = state.requests.find((one) => one.id === change.id);
      if (!request)
        throw new AccessError(
          "This request is gone",
          "Close this panel to see the requests that are left.",
        );
      if (!canDecideRequest(request, actor, now)) {
        throw new AccessError(
          "You can't decide this request",
          "It has expired, was already decided, or was sent to someone else.",
        );
      }
      const approved = change.decision === "approved";
      const decided: AccessRequest = {
        ...request,
        status: change.decision,
        decidedBy: actor.name,
        history: [
          log(approved ? "allowed" : "refused", approved ? "Approved" : "Denied", change.note),
          ...request.history,
        ],
      };
      return {
        ...state,
        requests: state.requests.map((one) => (one.id === decided.id ? decided : one)),
      };
    }

    case "add-server": {
      checkServer(state, change.draft, change.tools);
      if (!change.draft.owner)
        throw new AccessError("Choose an owner", "Someone has to answer for what it does.");
      if (state.items.some((item) => item.id === change.id)) {
        throw new AccessError("This server is already added", "Find it on the Approved tab.");
      }
      const server: AccessItem = {
        id: change.id,
        name: change.draft.name.trim(),
        kind: "mcp_server",
        platform: "In-house",
        status: "active",
        createdBy: actor.name,
        owner: change.draft.owner,
        grants: [],
        connection: connectionOf(change.draft, change.tools),
        history: [
          log(
            "allowed",
            `MCP server connected, with ${change.tools.length} ${change.tools.length === 1 ? "tool" : "tools"}`,
          ),
        ],
      };
      return { ...state, items: [...state.items, server] };
    }

    case "edit-server": {
      const server = activeItemOf(state, change.id);
      const before = server.connection;
      if (!before)
        throw new AccessError(
          `${server.name} isn't an MCP server`,
          "Only MCP servers have a connection to change.",
        );
      checkServer(state, change.draft, change.tools, server.id);
      const after = connectionOf(change.draft, change.tools);
      const changed = [
        before.url !== after.url && "server address",
        before.signIn !== after.signIn && "sign-in",
        after.signIn === "API key" && before.headerName !== after.headerName && "header name",
        after.signIn === "API key" && change.keyReplaced && "API key replaced",
        before.country !== after.country && "where its data is kept",
        !sameTools(before.tools, after.tools) && "tools",
      ].filter(Boolean);
      if (changed.length === 0) return state;
      const lost = grantsLost(state.items, server.id, change.tools);
      return {
        ...state,
        items: state.items.map((item) => {
          if (item.id === server.id) {
            return {
              ...item,
              connection: after,
              history: [
                log("changed", `Connection changed: ${changed.join(", ")}`),
                ...item.history,
              ],
            };
          }
          const gone = lost.get(item.id);
          if (!gone) return item;
          return {
            ...item,
            grants: item.grants.filter((grant) => !gone.includes(grant)),
            history: [
              log(
                "changed",
                `Access changed: removed ${grantNames(gone)}`,
                `Taken off ${server.name}.`,
              ),
              ...item.history,
            ],
          };
        }),
      };
    }
  }
}

/** The grants each item would lose if a server kept only these tools, by item id. */
export function grantsLost(items: AccessItem[], serverId: string, tools: Tool[]) {
  const kept = new Set(tools.map((tool) => tool.name));
  const lost = new Map<string, string[]>();
  for (const item of items) {
    const gone = item.grants.filter((grant) => {
      const { source, name } = readGrant(grant);
      return source === serverId && !kept.has(name);
    });
    if (gone.length) lost.set(item.id, gone);
  }
  return lost;
}

/** Checks the address and that nothing else has this name or address. */
export function checkAddress(items: AccessItem[], draft: ServerDraft, editing?: string) {
  if (!/^https:\/\/[^\s/]+\.\S+$/.test(draft.url.trim())) {
    throw new AccessError(
      "Check the address",
      "It must start with https://, such as https://tools.example.com/mcp.",
    );
  }
  const others = items.filter((item) => item.connection && item.id !== editing);
  const name = draft.name.trim().toLowerCase();
  const sameName = others.find((item) => item.name.toLowerCase() === name);
  if (sameName)
    throw new AccessError(
      "This name is taken",
      `An MCP server called ${sameName.name} already exists. Choose another name.`,
    );
  const sameUrl = others.find((item) => item.connection?.url === draft.url.trim());
  if (sameUrl)
    throw new AccessError(
      "This address is taken",
      `${sameUrl.name} already uses it. Check the address, or edit that server instead.`,
    );
}

function checkServer(state: AccessState, draft: ServerDraft, tools: Tool[], editing?: string) {
  if (!draft.name.trim())
    throw new AccessError(
      "Give the server a name",
      "People look for it by name when they choose an agent's tools.",
    );
  if (!draft.country)
    throw new AccessError(
      "Say where its data is kept",
      "Choose the country, in the connection details.",
    );
  checkAddress(state.items, draft, editing);
  if (tools.length === 0)
    throw new AccessError("Choose a tool", "Tick at least one, so agents have something to use.");
  if (tools.some((tool) => tool.data.length === 0)) {
    throw new AccessError(
      "Choose the kinds of data",
      "Tick at least one for each tool, so your policies know when they apply.",
    );
  }
}

function connectionOf(draft: ServerDraft, tools: Tool[]) {
  return {
    url: draft.url.trim(),
    signIn: draft.signIn,
    headerName: draft.signIn === "API key" ? draft.headerName.trim() : "",
    country: draft.country,
    tools,
  };
}

function sameTools(a: Tool[], b: Tool[]) {
  const sameData = (one: Tool, other: Tool) =>
    one.data.length === other.data.length && one.data.every((kind) => other.data.includes(kind));
  return (
    a.length === b.length &&
    a.every((tool) => b.some((other) => other.name === tool.name && sameData(tool, other)))
  );
}

function itemOf(state: AccessState, id: string) {
  const item = state.items.find((one) => one.id === id);
  if (!item) throw new AccessError("This item is gone", "Close this panel to see what's left.");
  return item;
}

function activeItemOf(state: AccessState, id: string) {
  const item = itemOf(state, id);
  if (item.status !== "active")
    throw new AccessError(
      `${item.name} isn't approved`,
      "Approve it first, then make this change.",
    );
  return item;
}

function updateItems(
  state: AccessState,
  ids: string[],
  update: (item: AccessItem) => AccessItem,
): AccessState {
  return {
    ...state,
    items: state.items.map((item) => (ids.includes(item.id) ? update(item) : item)),
  };
}
