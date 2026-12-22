import { Heading } from "@astryxdesign/core/Heading";
import { Icon } from "@astryxdesign/core/Icon";
import { Switch } from "@astryxdesign/core/Switch";
import { Text } from "@astryxdesign/core/Text";
import { ModelIcon, PersonIcon, ServerIcon } from "../../../shared/components/astryx/icons";
import type { AccessItem, Tool } from "../../../shared/services/access/access-types";
import { grantId, MODELS } from "../../../shared/utils/grants";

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
      icon: ModelIcon,
      isBlocked: false,
      tools: models.map((name): Tool => ({ name, data: "" })),
    },
    ...servers.map((server) => ({
      id: server.id,
      name: server.name,
      icon: ServerIcon,
      isBlocked: server.status !== "active",
      tools: server.connection?.tools ?? [],
    })),
  ];
  return (
    <div className="flex flex-col gap-6">
      {groups.map((group) => (
        <section key={group.id} className="flex flex-col gap-1" aria-label={group.name}>
          <span className="flex items-center gap-2 pb-1">
            <Icon icon={group.icon} size="sm" color="secondary" />
            <Heading level={3}>{group.name}</Heading>
            {group.isBlocked ? <Text className="text-danger-text">Blocked</Text> : null}
          </span>
          <ul className="flex flex-col divide-y divide-line">
            {group.tools.map((tool) => {
              const id = grantId(group.id, tool.name);
              const isOn = grants.includes(id);
              return (
                <li key={id} className="py-2.5">
                  <Switch
                    label={tool.name}
                    description={[tool.data, tool.askPolicy ? "A person approves each use" : ""]
                      .filter(Boolean)
                      .join(". ")}
                    labelIcon={tool.askPolicy ? PersonIcon : undefined}
                    labelPosition="start"
                    labelSpacing="spread"
                    width="100%"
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
