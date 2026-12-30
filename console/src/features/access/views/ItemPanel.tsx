import { Button } from "@astryxdesign/core/Button";
import { Heading } from "@astryxdesign/core/Heading";
import { Icon } from "@astryxdesign/core/Icon";
import { IconButton } from "@astryxdesign/core/IconButton";
import { Link } from "@astryxdesign/core/Link";
import { MetadataList, MetadataListItem } from "@astryxdesign/core/MetadataList";
import { Selector } from "@astryxdesign/core/Selector";
import { Tab } from "@astryxdesign/core/TabList";
import { Text } from "@astryxdesign/core/Text";
import { useState } from "react";
import { HistoryList } from "../../../shared/components/astryx/HistoryList";
import {
  AllowedIcon,
  CrossIcon,
  EditIcon,
  RefusedIcon,
} from "../../../shared/components/astryx/icons";
import { OwnerName } from "../../../shared/components/astryx/OwnerName";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";
import { PanelTabs } from "../../../shared/components/astryx/PanelTabs";
import { itemTones, StatusBadge } from "../../../shared/components/astryx/StatusBadge";
import { itemStatusLabels, kindLabels } from "../../../shared/constants/access-labels";
import type { AccessItem } from "../../../shared/services/access/access-types";
import { formatDay, formatTime } from "../../../shared/utils/format";
import { agentsUsing, readGrant, sameGrants } from "../../../shared/utils/grants";
import type { Refusal } from "../../../shared/utils/refusal";
import { toolNote } from "../utils/tool-note";
import { vendorNotice } from "../utils/vendor-notice";
import { ToolSwitches } from "./ToolSwitches";

export type ItemPanelProps = {
  item: AccessItem;
  items: AccessItem[];
  people: string[];
  models: string[];
  canChange: boolean;
  isSaving: boolean;
  error?: Refusal;
  onClose: () => void;
  onOpen: (id: string) => void;
  onApprove: () => void;
  onStop: () => void;
  onUnblock: () => void;
  onEditServer: () => void;
  onSaveGrants: (grants: string[]) => void;
  onSaveOwner: (owner: string) => void;
};

/** One agent or MCP server: its details, connection, tools and history, and what can be done with it. */
export function ItemPanel(props: ItemPanelProps) {
  const { item } = props;
  const [tab, setTab] = useState("details");
  const [draft, setDraft] = useState(item.grants);
  const isNew = item.status === "new";
  const canEdit = props.canChange && item.status === "active";
  const isDirty = canEdit && !item.connection && !sameGrants(draft, item.grants);
  const stopped =
    item.status === "blocked" ? item.history.find((entry) => entry.kind === "refused") : undefined;

  return (
    <PanelLayout
      title={item.name}
      badge={<StatusBadge tone={itemTones[item.status]} label={itemStatusLabels[item.status]} />}
      onClose={props.onClose}
      notices={[
        stopped && {
          status: "error",
          title: `${stopped.what} by ${stopped.who}`,
          description: stopped.why,
        },
        vendorNotice([item]),
      ]}
      error={props.error}
      footer={
        !props.canChange ? undefined : tab === "tools" && canEdit && !item.connection ? (
          <>
            <Button
              label="Discard"
              isDisabled={!isDirty || props.isSaving}
              onClick={() => setDraft(item.grants)}
            />
            <Button
              label="Save"
              variant="primary"
              isDisabled={!isDirty}
              isLoading={props.isSaving}
              onClick={() => props.onSaveGrants(draft)}
            />
          </>
        ) : tab === "connection" && canEdit ? (
          <Button
            label="Edit connection"
            variant="primary"
            icon={<Icon icon={EditIcon} size="xsm" />}
            onClick={props.onEditServer}
          />
        ) : isNew ? (
          <>
            <Button
              label="Reject"
              variant="destructive"
              icon={<Icon icon={CrossIcon} size="xsm" />}
              onClick={props.onStop}
            />
            <Button
              label="Approve"
              variant="primary"
              icon={<Icon icon={AllowedIcon} size="xsm" />}
              onClick={props.onApprove}
            />
          </>
        ) : item.status === "active" ? (
          <Button
            label="Block"
            variant="destructive"
            icon={<Icon icon={RefusedIcon} size="xsm" />}
            onClick={props.onStop}
          />
        ) : (
          <Button
            label={item.owner ? "Unblock" : "Approve"}
            variant="primary"
            icon={item.owner ? undefined : <Icon icon={AllowedIcon} size="xsm" />}
            onClick={props.onUnblock}
          />
        )
      }
    >
      <PanelTabs value={tab} onChange={setTab}>
        <Tab value="details" label="Details" />
        {item.connection ? <Tab value="connection" label="Connection" /> : null}
        {isNew ? null : <Tab value="tools" label="Tools" />}
        <Tab value="history" label="Audit log" />
      </PanelTabs>
      {tab === "details" ? <Details {...props} canEdit={canEdit} /> : null}
      {tab === "connection" && item.connection ? (
        <ConnectionDetails connection={item.connection} />
      ) : null}
      {tab === "tools" ? (
        item.connection ? (
          <ServerTools item={item} items={props.items} onOpen={props.onOpen} />
        ) : (
          <ToolSwitches
            models={props.models}
            servers={props.items.filter((one) => one.connection)}
            grants={canEdit ? draft : item.grants}
            onChange={canEdit ? setDraft : undefined}
          />
        )
      ) : null}
      {tab === "history" ? <HistoryList history={item.history} /> : null}
    </PanelLayout>
  );
}

function Details(props: ItemPanelProps & { canEdit: boolean }) {
  const { item, canEdit } = props;
  const [isChoosingOwner, setChoosingOwner] = useState(false);
  const given = item.history.find((entry) => entry.kind === "allowed");

  return (
    <MetadataList columns={2}>
      <MetadataListItem label="Type">{kindLabels[item.kind]}</MetadataListItem>
      <MetadataListItem label="Platform">{item.platform}</MetadataListItem>
      <MetadataListItem label="Created by">{item.createdBy}</MetadataListItem>
      {item.status === "new" ? null : (
        <MetadataListItem label="Owner">
          {isChoosingOwner ? (
            <Selector
              label="Owner"
              isLabelHidden
              placeholder="Choose a person"
              options={props.people}
              value={item.ownerHasLeft ? undefined : item.owner}
              isLoading={props.isSaving}
              onChange={(owner) => {
                setChoosingOwner(false);
                if (owner) props.onSaveOwner(owner);
              }}
            />
          ) : (
            <span className="flex items-start gap-1">
              <OwnerName item={item} />
              {canEdit ? (
                <IconButton
                  label="Change owner"
                  tooltip="Change owner"
                  size="sm"
                  variant="ghost"
                  // Taller than the line, so it's drawn over the space around it.
                  className="-my-1.5"
                  icon={<Icon icon={EditIcon} />}
                  onClick={() => setChoosingOwner(true)}
                />
              ) : null}
            </span>
          )}
        </MetadataListItem>
      )}
      {item.found ? (
        <>
          <MetadataListItem label="First seen">{formatDay(item.found.at)}</MetadataListItem>
          <MetadataListItem label="Last 7 days">{item.found.activity}</MetadataListItem>
          <MetadataListItem label="Found through">{item.found.through}</MetadataListItem>
        </>
      ) : null}
      {item.status === "new" ? null : (
        <>
          <MetadataListItem label="Access given">
            {given ? formatTime(given.at) : "Before Auro kept this"}
          </MetadataListItem>
          <MetadataListItem label="Given by">
            {given ? given.who : "Before Auro kept this"}
          </MetadataListItem>
          <MetadataListItem label="Last reviewed">
            {item.lastReviewed ? formatDay(item.lastReviewed) : "Not yet"}
          </MetadataListItem>
        </>
      )}
    </MetadataList>
  );
}

function ConnectionDetails({ connection }: { connection: NonNullable<AccessItem["connection"]> }) {
  return (
    <MetadataList columns={1} label={{ position: "top" }}>
      <MetadataListItem label="Server address">
        <span className="font-mono break-all">{connection.url}</span>
      </MetadataListItem>
      <MetadataListItem label="Sign-in">
        {connection.signIn === "API key" ? `API key in ${connection.headerName}, saved` : "None"}
      </MetadataListItem>
      <MetadataListItem label="Where its data is kept">{connection.country}</MetadataListItem>
    </MetadataList>
  );
}

function ServerTools(props: {
  item: AccessItem;
  items: AccessItem[];
  onOpen: (id: string) => void;
}) {
  const tools = props.item.connection?.tools ?? [];
  const users = agentsUsing(props.item.id, props.items);
  return (
    // Laid out as an agent's Tools tab is, without its switches.
    <div className="flex flex-col gap-6">
      <section className="flex flex-col gap-1">
        <Heading level={4} accessibilityLevel={3} className="pb-1">
          Available tools
        </Heading>
        <ul className="flex flex-col">
          {tools.map((tool) => (
            <li key={tool.name} className="flex flex-col py-2.5">
              <Text weight="medium" color="secondary">
                {tool.name}
              </Text>
              <Text type="supporting" color="secondary">
                {toolNote(tool)}
              </Text>
            </li>
          ))}
        </ul>
      </section>
      <section className="flex flex-col gap-1">
        <Heading level={4} accessibilityLevel={3} className="pb-1">
          Agents that may use it
        </Heading>
        {users.length === 0 ? (
          <Text as="p" color="secondary">
            None yet. Open an agent and switch its tools on.
          </Text>
        ) : (
          <ul className="flex flex-col">
            {users.map((user) => {
              const count = user.grants.filter(
                (grant) => readGrant(grant).source === props.item.id,
              ).length;
              return (
                <li key={user.id} className="flex flex-col items-start py-2.5">
                  <Link weight="medium" onClick={() => props.onOpen(user.id)}>
                    {user.name}
                  </Link>
                  <Text type="supporting" color="secondary">
                    {count} of {tools.length} tools
                  </Text>
                </li>
              );
            })}
          </ul>
        )}
      </section>
    </div>
  );
}
