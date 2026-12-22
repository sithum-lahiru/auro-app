import type { AccessItem } from "../services/access/access-types";

/** The source part of a grant to use a model. Any other source is a server's id. */
export const MODELS = "models";

export function grantId(source: string, name: string) {
  return `${source}:${name}`;
}

/** A grant's source and name. A tool's name may hold a colon, and a source can't. */
export function readGrant(grant: string) {
  const at = grant.indexOf(":");
  return { source: grant.slice(0, at), name: grant.slice(at + 1) };
}

export function grantNames(grants: string[]) {
  return grants.map((grant) => readGrant(grant).name).join(", ");
}

/** What an agent may use in a line, such as "Model Y, Case system (2)". */
export function describeGrants(grants: string[], items: AccessItem[]) {
  if (grants.length === 0) return "Nothing through Auro";
  const models: string[] = [];
  const perServer = new Map<string, number>();
  for (const grant of grants) {
    const { source, name } = readGrant(grant);
    if (source === MODELS) models.push(name);
    else perServer.set(source, (perServer.get(source) ?? 0) + 1);
  }
  const servers = [...perServer].map(([id, count]) => {
    const name = items.find((item) => item.id === id)?.name ?? id;
    return `${name} (${count})`;
  });
  return [...models, ...servers].join(", ");
}

/** The approved agents that may use at least one of a server's tools. */
export function agentsUsing(serverId: string, items: AccessItem[]) {
  return items.filter(
    (item) =>
      item.status === "active" && item.grants.some((grant) => readGrant(grant).source === serverId),
  );
}

export function sameGrants(a: string[], b: string[]) {
  return a.length === b.length && a.every((grant) => b.includes(grant));
}
