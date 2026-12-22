import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { SegmentedControl, SegmentedControlItem } from "@astryxdesign/core/SegmentedControl";
import { TextInput } from "@astryxdesign/core/TextInput";
import { itemStatusLabels } from "../constants/labels";
import { useAccessQuery } from "../hooks/use-access-query";
import { useActor } from "../hooks/use-actor";
import { type AccessItem, ItemStatus } from "../services/access-types";
import { AgentIcon, PlusIcon, ServerIcon } from "../theme/icons";
import { KindFilter } from "../utils/search-params";
import { PermissionTable } from "../views/PermissionTable";
import { StatusCards } from "../views/StatusCards";
import { itemTones } from "../views/StatusMark";
import { LoadState } from "./LoadState";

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
    <div className="flex flex-col gap-5">
      <StatusCards
        label="Status"
        value={props.status}
        onChange={props.onStatusChange}
        cards={Object.values(ItemStatus).map((status) => ({
          value: status,
          label: itemStatusLabels[status],
          tone: itemTones[status],
          count: ofKind.filter((item) => item.status === status).length,
        }))}
      />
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
          <SegmentedControl
            label="Type"
            value={props.kind}
            onChange={(value) => {
              const kind = Object.values(KindFilter).find((one) => one === value);
              if (kind) props.onKindChange(kind);
            }}
          >
            <SegmentedControlItem value="all" label="All" />
            <SegmentedControlItem
              value="agents"
              label="Agents"
              icon={<Icon icon={AgentIcon} size="sm" />}
            />
            <SegmentedControlItem
              value="servers"
              label="MCP servers"
              icon={<Icon icon={ServerIcon} size="sm" />}
            />
          </SegmentedControl>
        </div>
        {canChange ? (
          <Button
            label="Add MCP server"
            variant="primary"
            icon={<Icon icon={PlusIcon} />}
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
    </div>
  );
}
