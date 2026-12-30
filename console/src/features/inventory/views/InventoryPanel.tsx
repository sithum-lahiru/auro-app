import { Button } from "@astryxdesign/core/Button";
import { Heading } from "@astryxdesign/core/Heading";
import { MetadataList, MetadataListItem } from "@astryxdesign/core/MetadataList";
import { Text } from "@astryxdesign/core/Text";
import { HistoryList } from "../../../shared/components/astryx/HistoryList";
import { OwnerName } from "../../../shared/components/astryx/OwnerName";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";
import { itemTones, StatusBadge } from "../../../shared/components/astryx/StatusBadge";
import { itemStatusLabels, kindLabels } from "../../../shared/constants/access-labels";
import type { AccessItem } from "../../../shared/services/access/access-types";
import type { Use } from "../../../shared/services/demo/usage";
import { formatDay } from "../../../shared/utils/format";
import { canReach, lastUsed, modelOf } from "../utils/describe";
import { ReviewDate } from "./ReviewDate";
import { WhoUsedIt } from "./WhoUsedIt";

export type InventoryPanelProps = {
  item: AccessItem;
  /** Every item, to name the servers an agent uses. */
  items: AccessItem[];
  /** Its uses in the last 30 days, when Auro has a record of each. */
  uses?: Use[];
  onClose: () => void;
  onOpenAccess: () => void;
};

/** One item's details, read-only. Changing it happens on Access Control. */
export function InventoryPanel({ item, items, uses, onClose, onOpenAccess }: InventoryPanelProps) {
  const reviews = item.history.filter(({ kind }) => kind === "allowed" || kind === "refused");
  const isNew = item.status === "new";
  return (
    <PanelLayout
      title={item.name}
      badge={<StatusBadge tone={itemTones[item.status]} label={itemStatusLabels[item.status]} />}
      onClose={onClose}
      footer={<Button label="Open in Access Control" onClick={onOpenAccess} />}
    >
      <MetadataList columns={2}>
        <MetadataListItem label="Type">{kindLabels[item.kind]}</MetadataListItem>
        <MetadataListItem label="Platform">{item.platform}</MetadataListItem>
        <MetadataListItem label="Created by">{item.createdBy}</MetadataListItem>
        {isNew ? null : (
          <>
            <MetadataListItem label="Owner">
              <OwnerName item={item} />
            </MetadataListItem>
            <MetadataListItem label="Last reviewed">
              {item.lastReviewed ? formatDay(item.lastReviewed) : "Not yet"}
            </MetadataListItem>
            <MetadataListItem label="Next review">
              <ReviewDate item={item} />
            </MetadataListItem>
          </>
        )}
        {item.kind === "mcp_server" ? null : (
          <MetadataListItem label="Model">{modelOf(item)}</MetadataListItem>
        )}
        {item.found ? (
          <>
            <MetadataListItem label="First seen">{formatDay(item.found.at)}</MetadataListItem>
            <MetadataListItem label="Found through">{item.found.through}</MetadataListItem>
            <MetadataListItem label="Last 7 days">{item.found.activity}</MetadataListItem>
          </>
        ) : null}
      </MetadataList>
      {uses && uses.length > 0 ? (
        // Keyed, so another item starts on its own first week.
        <WhoUsedIt key={item.id} uses={uses} />
      ) : isNew ? null : (
        <section className="flex flex-col gap-3">
          <Heading level={3}>Use in the last 30 days</Heading>
          <MetadataList columns={2}>
            <MetadataListItem label="People">{item.usage?.people ?? 0}</MetadataListItem>
            <MetadataListItem label="Uses">
              {(item.usage?.runs ?? 0).toLocaleString("en")}
            </MetadataListItem>
            <MetadataListItem label="Last used">{lastUsed(item)}</MetadataListItem>
          </MetadataList>
        </section>
      )}
      <section className="flex flex-col gap-2">
        <Heading level={3}>{item.connection ? "Tools it offers" : "Can reach"}</Heading>
        {item.connection ? (
          <ul className="flex flex-col divide-y divide-line">
            {item.connection.tools.map((tool) => (
              <li key={tool.name} className="flex flex-col py-2.5">
                <Text>{tool.name}</Text>
                <Text type="supporting" color="secondary">
                  {tool.data.join(", ")}
                </Text>
              </li>
            ))}
          </ul>
        ) : (
          <Text as="p">{canReach(item, items)}</Text>
        )}
      </section>
      {isNew ? null : (
        <section className="flex flex-col gap-3">
          <Heading level={3}>Review log</Heading>
          {reviews.length > 0 ? (
            <HistoryList history={reviews} />
          ) : (
            <Text as="p" color="secondary">
              {item.lastReviewed
                ? `Last reviewed ${formatDay(item.lastReviewed)}, before Auro kept a log of who.`
                : "No review yet."}
            </Text>
          )}
        </section>
      )}
    </PanelLayout>
  );
}
