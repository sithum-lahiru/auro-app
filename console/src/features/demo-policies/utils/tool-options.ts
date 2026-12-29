import type { SelectorOptionType } from "@astryxdesign/core/Selector";
import type { AccessItem } from "../../../shared/services/access/access-types";
import { serversIn } from "../../../shared/services/demo/policy-rules";
import { ANY } from "../../../shared/services/demo/policy-types";

/** Every tool, under the server it's on. With `hasAny`, any tool can be chosen too. */
export function toolOptions(items: AccessItem[], hasAny: boolean): SelectorOptionType[] {
  const servers = serversIn(items).map(({ name, tools }) => ({
    type: "section" as const,
    title: name,
    options: [
      ...(hasAny ? [{ value: `${name}|${ANY}`, label: `any tool in ${name}` }] : []),
      ...tools.map((tool) => ({ value: `${name}|${tool.name}`, label: tool.name })),
    ],
  }));
  return hasAny ? [{ value: ANY, label: "any tool" }, ...servers] : servers;
}
