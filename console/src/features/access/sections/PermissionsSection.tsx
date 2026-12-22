import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { Selector } from "@astryxdesign/core/Selector";
import { TextInput } from "@astryxdesign/core/TextInput";
import { itemStatusLabels } from "../constants/labels";
import { useAccessQuery } from "../hooks/use-access-query";
import { useActor } from "../hooks/use-actor";
import { type AccessItem, ItemStatus } from "../services/access-types";
import { AgentIcon, PlusIcon, ServerIcon } from "../theme/icons";
import { KindFilter } from "../utils/search-params";
import { PermissionTable } from "../views/PermissionTable";
import { StatusFilter } from "../views/StatusFilter";
import { itemTones } from "../views/StatusMark";
import { StatusSection } from "../views/StatusSection";
import { LoadState } from "./LoadState";

const kinds = [
  { value: KindFilter.all, label: "All types" },
  { value: KindFilter.agents, label: "Agents", icon: <Icon icon={AgentIcon} size="sm" /> },
  { value: KindFilter.servers, label: "MCP servers", icon: <Icon icon={ServerIcon} size="sm" /> },
];

export type PermissionsSectionProps = {
  status: ItemStatus;
  kind: KindFilter;
  q: string;
  onStatusChange: (status: ItemStatus) => void;
  onKindChange: (kind: KindFilter) => void;
  onSearchChange: (q: string) => void;
  onOpen: (id: string) => void;
  onAdd: () => void;
  onApprove: (ids: string[]) => void;
  onStop: (ids: string[]) => void;
};

export function PermissionsSection(props: PermissionsSectionProps) {
  const query = useAccessQuery();
  const { canChange } = useActor();
  if (!query.data) return <LoadState isError={query.isError} onRetry={() => query.refetch()} />;

  const { items } = query.data;
  const isKind = (item: AccessItem) =>
    props.kind === "all" || (props.kind === "servers") === (item.kind === "mcp_server");
  const ofKind = items.filter(isKind);
  const needle = props.q.trim().toLowerCase();
  const shown = ofKind.filter(
    (item) => item.status === props.status && item.name.toLowerCase().includes(needle),
  );

  return (
    <div className="flex flex-col gap-8">
      <StatusFilter
        value={props.status}
        onChange={props.onStatusChange}
        options={Object.values(ItemStatus).map((status) => ({
          value: status,
          label: itemStatusLabels[status],
          count: ofKind.filter((item) => item.status === status).length,
        }))}
      />
      <StatusSection
        tone={itemTones[props.status]}
        title={`${shown.length} ${itemStatusLabels[props.status].toLowerCase()}`}
      >
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-3">
            <TextInput
              label="Search by name"
              isLabelHidden
              type="search"
              placeholder="Search by name"
              startIcon="search"
              hasClear
              width={260}
              value={props.q}
              onChange={props.onSearchChange}
            />
            <Selector
              label="Type"
              isLabelHidden
              width={170}
              options={kinds}
              value={props.kind}
              onChange={(value) => {
                const kind = Object.values(KindFilter).find((one) => one === value);
                if (kind) props.onKindChange(kind);
              }}
            />
          </div>
          {canChange ? (
            <Button
              label="Add MCP server"
              variant="primary"
              icon={<Icon icon={PlusIcon} size="xsm" />}
              onClick={props.onAdd}
            />
          ) : null}
        </div>
        <PermissionTable
          status={props.status}
          items={shown}
          allItems={items}
          canChange={canChange}
          emptyTitle={
            needle
              ? "Nothing matches that name"
              : props.status === "new"
                ? "Nothing to review"
                : "Nothing here"
          }
          onOpen={props.onOpen}
          onApprove={props.onApprove}
          onStop={props.onStop}
        />
      </StatusSection>
    </div>
  );
}
