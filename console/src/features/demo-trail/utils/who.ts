import type { TrailRecord } from "../../../shared/services/demo/trail-types";

/** Who a record is about: the person first when there is one, and what they used. */
export function whoOf({ agent, person }: Pick<TrailRecord, "agent" | "person">) {
  if (!agent) return { name: person ?? "Unknown", detail: "in Auro" };
  if (!person) return { name: agent, detail: "on its own" };
  return { name: person, detail: `using ${agent}` };
}
