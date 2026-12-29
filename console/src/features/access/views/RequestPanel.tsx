import { Button } from "@astryxdesign/core/Button";
import { MetadataList, MetadataListItem } from "@astryxdesign/core/MetadataList";
import { Tab, TabList } from "@astryxdesign/core/TabList";
import { Text } from "@astryxdesign/core/Text";
import { TextArea } from "@astryxdesign/core/TextArea";
import { useState } from "react";
import { HistoryList } from "../../../shared/components/astryx/HistoryList";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";
import { requestTones, StatusMark } from "../../../shared/components/astryx/StatusMark";
import { requestStatusLabels } from "../../../shared/constants/access-labels";
import type { AccessRequest } from "../../../shared/services/access/access-types";
import { formatExpiresIn, formatTime } from "../../../shared/utils/format";

export type RequestPanelProps = {
  request: AccessRequest;
  canDecide: boolean;
  /** Whether this person's role could decide requests sent to them. */
  canChange: boolean;
  isSaving: boolean;
  error?: string;
  onClose: () => void;
  onDecide: (decision: "approved" | "denied", note: string) => void;
};

/** One request for a person to approve a single use of a tool. */
export function RequestPanel(props: RequestPanelProps) {
  const { request } = props;
  const [tab, setTab] = useState("details");
  const [note, setNote] = useState("");
  return (
    <PanelLayout
      title={request.tool}
      subtitle={
        <StatusMark
          tone={requestTones[request.status]}
          label={requestStatusLabels[request.status]}
        />
      }
      onClose={props.onClose}
      error={props.error}
      footer={
        props.canDecide ? (
          <>
            <Button
              label="Approve"
              variant="primary"
              isLoading={props.isSaving}
              onClick={() => props.onDecide("approved", note)}
            />
            <Button
              label="Deny"
              isDisabled={props.isSaving}
              onClick={() => props.onDecide("denied", note)}
            />
          </>
        ) : undefined
      }
    >
      <TabList value={tab} onChange={setTab} hasDivider edge="outset">
        <Tab value="details" label="Details" />
        <Tab value="history" label="Audit log" />
      </TabList>
      {tab === "history" ? (
        <HistoryList history={request.history} />
      ) : (
        <>
          <MetadataList columns={2}>
            <MetadataListItem label="Asked by">{request.agent}</MetadataListItem>
            <MetadataListItem label="MCP server">{request.server}</MetadataListItem>
            <MetadataListItem label="Policy">{request.policy}</MetadataListItem>
            <MetadataListItem label="Sent to">{request.askedOf.join(", ")}</MetadataListItem>
            <MetadataListItem label="Asked">{formatTime(request.askedAt)}</MetadataListItem>
            {request.status === "waiting" ? (
              <MetadataListItem label="Expires">
                {formatExpiresIn(request.expiresAt)}
              </MetadataListItem>
            ) : null}
          </MetadataList>
          {props.canDecide ? (
            <TextArea label="Note" isOptional value={note} onChange={setNote} maxLength={500} />
          ) : request.status === "waiting" && props.canChange ? (
            <Text as="p" color="secondary">
              This was not sent to you, so you can read it but not decide it.
            </Text>
          ) : null}
        </>
      )}
    </PanelLayout>
  );
}
