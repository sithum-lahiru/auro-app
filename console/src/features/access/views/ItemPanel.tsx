import { Banner } from "@astryxdesign/core/Banner";
import { Button } from "@astryxdesign/core/Button";
import { Heading } from "@astryxdesign/core/Heading";
import { Icon } from "@astryxdesign/core/Icon";
import { IconButton } from "@astryxdesign/core/IconButton";
import { Link } from "@astryxdesign/core/Link";
import { MetadataList, MetadataListItem } from "@astryxdesign/core/MetadataList";
import { Selector } from "@astryxdesign/core/Selector";
import { Tab, TabList } from "@astryxdesign/core/TabList";
import { Text } from "@astryxdesign/core/Text";
import { useState } from "react";
import { HistoryList } from "../../../shared/components/astryx/HistoryList";
import { EditIcon, PersonIcon } from "../../../shared/components/astryx/icons";
import { OwnerName } from "../../../shared/components/astryx/OwnerName";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";
import { itemTones, StatusMark } from "../../../shared/components/astryx/StatusMark";
import { itemStatusLabels, kindLabels } from "../../../shared/constants/access-labels";
import type { AccessItem } from "../../../shared/services/access/access-types";
import { formatDay, formatTime } from "../../../shared/utils/format";
import { agentsUsing, readGrant, sameGrants } from "../../../shared/utils/grants";
import { ToolSwitches } from "./ToolSwitches";
import { VendorNote } from "./VendorNote";

export type ItemPanelProps = {
  item: AccessItem;
  items: AccessItem[];
  people: string[];
  models: string[];
  canChange: boolean;
  isSaving: boolean;
  error?: string;
  onClose: () => void;
  onOpen: (id: string) => void;
  onApprove: () => void;
  onStop: () => void;
  onUnblock: () => void;
  onEditServer: () => void;
  onSaveGrants: (grants: string[]) => void;
  onSaveOwner: (owner: string) => void;
  /** Whether closing would lose tool changes that aren't saved. */
  onDirtyChange: (isDirty: boolean) => void;
};

/** One agent or MCP server: its details, tools and history, and what can be done with it. */
export function ItemPanel(props: ItemPanelProps) {
  const { item } = props;
  const [tab, setTab] = useState("details");
  const [draft, setDraft] = useState(item.grants);
  const isNew = item.status === "new";
  const canEdit = props.canChange && item.status === "active";
  const isDirty = canEdit && !item.connection && !sameGrants(draft, item.grants);

  function changeDraft(grants: string[]) {
    setDraft(grants);
    props.onDirtyChange(!sameGrants(grants, item.grants));
  }

  return (
    <PanelLayout
      title={item.name}
      subtitle={<StatusMark tone={itemTones[item.status]} label={itemStatusLabels[item.status]} />}
      onClose={props.onClose}
      error={props.error}
      footer={
        !props.canChange ? undefined : tab === "tools" && canEdit && !item.connection ? (
          <>
            <Button
              label="Save"
              variant="primary"
              isDisabled={!isDirty}
              isLoading={props.isSaving}
              onClick={() => props.onSaveGrants(draft)}
            />
            <Button
              label="Discard changes"
              isDisabled={!isDirty || props.isSaving}
              onClick={() => changeDraft(item.grants)}
            />
          </>
        ) : isNew ? (
          <>
            <Button label="Approve" variant="primary" onClick={props.onApprove} />
            <Button label="Reject" onClick={props.onStop} />
          </>
        ) : item.status === "active" ? (
          <Button label="Block" onClick={props.onStop} />
        ) : (
          <Button
            label={item.owner ? "Unblock" : "Approve"}
            variant="primary"
            onClick={props.onUnblock}
          />
        )
      }
    >
      <TabList value={tab} onChange={setTab} hasDivider edge="outset">
        <Tab value="details" label="Details" />
        {isNew ? null : <Tab value="tools" label="Tools" />}
        <Tab value="history" label="Audit log" />
      </TabList>
      {tab === "details" ? <Details {...props} canEdit={canEdit} /> : null}
      {tab === "tools" ? (
        item.connection ? (
          <ServerTools item={item} items={props.items} onOpen={props.onOpen} />
        ) : (
          <ToolSwitches
            models={props.models}
            servers={props.items.filter((one) => one.connection)}
            grants={canEdit ? draft : item.grants}
            onChange={canEdit ? changeDraft : undefined}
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
  const stopped =
    item.status === "blocked" ? item.history.find((entry) => entry.kind === "refused") : undefined;
  const given = item.history.find((entry) => entry.kind === "allowed");

  return (
    <>
      {stopped ? (
        <Banner
          status="error"
          title={`${stopped.what} by ${stopped.who}`}
          description={stopped.why}
        />
      ) : null}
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
      {item.connection ? (
        <section className="flex flex-col gap-3">
          <span className="flex items-center justify-between">
            <Heading level={3}>Connection</Heading>
            {canEdit ? (
              <Button
                label="Edit connection"
                size="sm"
                icon={<Icon icon={EditIcon} />}
                onClick={props.onEditServer}
              />
            ) : null}
          </span>
          <MetadataList>
            <MetadataListItem label="Server address">
              <Text type="code" wordBreak="break-all">
                {item.connection.url}
              </Text>
            </MetadataListItem>
            <MetadataListItem label="Sign-in">
              {item.connection.signIn === "API key"
                ? `API key in ${item.connection.headerName}, saved`
                : "None"}
            </MetadataListItem>
            <MetadataListItem label="Where its data is kept">
              {item.connection.country}
            </MetadataListItem>
          </MetadataList>
        </section>
      ) : null}
      <VendorNote items={[item]} />
    </>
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
    <>
      <ul className="flex flex-col divide-y divide-line">
        {tools.map((tool) => (
          <li key={tool.name} className="flex items-center justify-between gap-3 py-2.5 first:pt-0">
            <span className="flex flex-col">
              <Text>{tool.name}</Text>
              <Text type="supporting" color="secondary">
                {tool.data}
              </Text>
            </span>
            {tool.askPolicy ? (
              <span className="flex items-center gap-1.5">
                <Icon icon={PersonIcon} size="sm" color="warning" />
                <Text type="supporting">A person approves each use</Text>
              </span>
            ) : null}
          </li>
        ))}
      </ul>
      <section className="flex flex-col gap-2">
        <Heading level={3}>Agents that may use it</Heading>
        {users.length === 0 ? (
          <Text as="p" color="secondary">
            None yet. Open an agent and switch its tools on.
          </Text>
        ) : (
          <ul className="flex flex-col divide-y divide-line">
            {users.map((user) => {
              const count = user.grants.filter(
                (grant) => readGrant(grant).source === props.item.id,
              ).length;
              return (
                <li key={user.id} className="flex items-center justify-between gap-3 py-2.5">
                  <Link onClick={() => props.onOpen(user.id)}>{user.name}</Link>
                  <Text color="secondary">
                    {count} of {tools.length} tools
                  </Text>
                </li>
              );
            })}
          </ul>
        )}
      </section>
    </>
  );
}
