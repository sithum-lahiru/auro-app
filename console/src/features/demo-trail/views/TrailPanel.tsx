import { Heading } from "@astryxdesign/core/Heading";
import { Icon } from "@astryxdesign/core/Icon";
import { IconButton } from "@astryxdesign/core/IconButton";
import { MetadataList, MetadataListItem } from "@astryxdesign/core/MetadataList";
import { Text } from "@astryxdesign/core/Text";
import { DiffLines } from "../../../shared/components/astryx/DiffLines";
import { CopyIcon } from "../../../shared/components/astryx/icons";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";
import { Chip, Link } from "../../../shared/components/ui";
import { requestStatusLabels } from "../../../shared/constants/access-labels";
import {
  trailEntryLabels,
  trailResultLabels,
  trailResultTones,
} from "../../../shared/constants/trail-labels";
import type { AccessState } from "../../../shared/services/access/access-types";
import type { DemoPolicy } from "../../../shared/services/demo/policy-types";
import type { TrailEntry, TrailRecord } from "../../../shared/services/demo/trail-types";
import { formatSpan, formatTime, formatUtc } from "../../../shared/utils/format";
import { linkOf } from "../utils/link-of";

const identities: Record<TrailEntry, string> = {
  gateway: "The agent signed in as itself",
  hook: "Named by the vendor's live hook",
  connect: "Named by the vendor's activity log",
  console: "Signed in to Auro",
};

export type TrailPanelProps = {
  record: TrailRecord;
  /** To link to the item or request behind the record. */
  access: AccessState;
  /** The policy that decided, when one did. */
  policy?: DemoPolicy;
  rulesVersion: string;
  onCopyId: () => void;
  onClose: () => void;
};

/** A part with a line above it in place of a heading, 24px from what's on either side. */
const separated = "mt-1 border-t border-line pt-6";

/** One record in full: who, what and when, then why. */
export function TrailPanel(props: TrailPanelProps) {
  const { record, access, policy, rulesVersion } = props;
  const { approval } = record;
  const isChange = record.result === "changed";
  const link = linkOf(record, access);
  return (
    <PanelLayout
      title={record.did}
      badge={<Chip tone={trailResultTones[record.result]}>{trailResultLabels[record.result]}</Chip>}
      onClose={props.onClose}
    >
      <MetadataList columns={2}>
        <MetadataListItem label="When">
          <span className="flex flex-col">
            <Text>{formatTime(record.at)}</Text>
            <Text type="supporting" color="secondary">
              {formatUtc(record.at)}
            </Text>
          </span>
        </MetadataListItem>
        <MetadataListItem label="Origin">
          {record.person ?? "Nobody. It ran on its own"}
        </MetadataListItem>
        {record.agent ? <MetadataListItem label="Using">{record.agent}</MetadataListItem> : null}
        {record.on ? <MetadataListItem label="On">{record.on}</MetadataListItem> : null}
        {record.data ? <MetadataListItem label="Data">{record.data}</MetadataListItem> : null}
        <MetadataListItem label="Entry point">{trailEntryLabels[record.entry]}</MetadataListItem>
        <MetadataListItem label="Identity">{identities[record.entry]}</MetadataListItem>
        <MetadataListItem label="Record ID">
          <span className="flex items-center gap-1">
            <span className="font-mono select-all">{record.id}</span>
            {/* Taller than the line, so it's drawn over the space around it. */}
            <IconButton
              label="Copy record ID"
              tooltip="Copy record ID"
              size="sm"
              variant="ghost"
              className="-my-1.5"
              icon={<Icon icon={CopyIcon} size="sm" />}
              onClick={props.onCopyId}
            />
          </span>
        </MetadataListItem>
      </MetadataList>

      <section aria-label="Why" className={separated}>
        {isChange ? (
          <MetadataList columns={2}>
            <MetadataListItem label="Reason">
              {record.reason || "No reason was given."}
            </MetadataListItem>
          </MetadataList>
        ) : (
          <MetadataList columns={2}>
            <MetadataListItem label="Policy">
              {policy ? <Link href={`/policies?policy=${policy.id}`}>{policy.name}</Link> : "None"}
            </MetadataListItem>
            <MetadataListItem label="Rules version">
              <span className="font-mono">{rulesVersion}</span>
            </MetadataListItem>
            <MetadataListItem label="Reason">{record.reason}</MetadataListItem>
          </MetadataList>
        )}
      </section>

      {record.diff ? (
        <section className="flex flex-col gap-3">
          <Heading level={3}>What changed</Heading>
          <DiffLines diff={record.diff} />
        </section>
      ) : null}

      {approval ? (
        <section aria-label="Approval" className={separated}>
          <MetadataList columns={2}>
            <MetadataListItem label="Answer">
              {requestStatusLabels[approval.status]}
              {approval.by ? ` by ${approval.by}` : ""}
            </MetadataListItem>
            <MetadataListItem label="Asked">{formatTime(approval.askedAt)}</MetadataListItem>
            {approval.at && approval.by ? (
              <MetadataListItem label="Took">
                {formatSpan(approval.askedAt, approval.at)}
              </MetadataListItem>
            ) : null}
          </MetadataList>
        </section>
      ) : null}

      {link ? (
        <p>
          <Link href={link.href}>{link.label}</Link>
        </p>
      ) : null}
    </PanelLayout>
  );
}
