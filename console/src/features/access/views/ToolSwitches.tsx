import { Heading } from "@astryxdesign/core/Heading";
import { Switch } from "@astryxdesign/core/Switch";
import { itemTones, StatusBadge } from "../../../shared/components/astryx/StatusBadge";
import { itemStatusLabels } from "../../../shared/constants/access-labels";
import type { AccessItem, Tool } from "../../../shared/services/access/access-types";
import { grantId, MODELS } from "../../../shared/utils/grants";
import { toolNote } from "../utils/tool-note";

export type ToolSwitchesProps = {
  models: string[];
  /** Every MCP server, blocked ones too. A blocked one's tools can't be changed. */
  servers: AccessItem[];
  grants: string[];
  /** Without it the switches only show what's allowed. */
  onChange?: (grants: string[]) => void;
};

/** A switch for each model and tool an agent could use, grouped by where it comes from. */
export function ToolSwitches({ models, servers, grants, onChange }: ToolSwitchesProps) {
  const groups = [
    {
      id: MODELS,
      name: "Models",
      isBlocked: false,
      tools: models.map((name): Tool => ({ name, data: [] })),
    },
    ...servers.map((server) => ({
      id: server.id,
      name: server.name,
      isBlocked: server.status !== "active",
      tools: server.connection?.tools ?? [],
    })),
  ];
  return (
    <div className="flex flex-col gap-6">
      {groups.map((group) => (
        <section key={group.id} className="flex flex-col gap-1" aria-label={group.name}>
          <span className="flex items-center gap-2 pb-1">
            <Heading level={4} accessibilityLevel={3}>
              {group.name}
            </Heading>
            {group.isBlocked ? (
              <StatusBadge tone={itemTones.blocked} label={itemStatusLabels.blocked} />
            ) : null}
          </span>
          <ul className="flex flex-col">
            {group.tools.map((tool) => {
              const id = grantId(group.id, tool.name);
              const isOn = grants.includes(id);
              return (
                <li key={id} className="py-2.5">
                  <Switch
                    size="sm"
                    label={tool.name}
                    description={toolNote(tool)}
                    value={isOn}
                    isDisabled={!onChange || group.isBlocked}
                    onChange={() =>
                      onChange?.(isOn ? grants.filter((one) => one !== id) : [...grants, id])
                    }
                  />
                </li>
              );
            })}
          </ul>
        </section>
      ))}
    </div>
  );
}
