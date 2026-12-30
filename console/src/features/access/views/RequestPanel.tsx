import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { MetadataList, MetadataListItem } from "@astryxdesign/core/MetadataList";
import { Tab } from "@astryxdesign/core/TabList";
import { TextArea } from "@astryxdesign/core/TextArea";
import { useState } from "react";
import { HistoryList } from "../../../shared/components/astryx/HistoryList";
import { AllowedIcon, CrossIcon } from "../../../shared/components/astryx/icons";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";
import { PanelTabs } from "../../../shared/components/astryx/PanelTabs";
import { requestTones, StatusBadge } from "../../../shared/components/astryx/StatusBadge";
import { requestStatusLabels } from "../../../shared/constants/access-labels";
import type { AccessRequest } from "../../../shared/services/access/access-types";
import { formatExpiresIn, formatTime } from "../../../shared/utils/format";
import type { Refusal } from "../../../shared/utils/refusal";

export type RequestPanelProps = {
  request: AccessRequest;
  canDecide: boolean;
  /** Whether this person's role could decide requests sent to them. */
  canChange: boolean;
  isSaving: boolean;
  error?: Refusal;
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
      badge={
        <StatusBadge
          tone={requestTones[request.status]}
          label={requestStatusLabels[request.status]}
        />
      }
      onClose={props.onClose}
      notices={[
        request.status === "waiting" && props.canChange && !props.canDecide
          ? {
              status: "info",
              title: "This was not sent to you, so you can read it but not decide it.",
            }
          : undefined,
      ]}
      error={props.error}
      footer={
        props.canDecide ? (
          <>
            <Button
              label="Deny"
              variant="destructive"
              icon={<Icon icon={CrossIcon} size="xsm" />}
              isDisabled={props.isSaving}
              onClick={() => props.onDecide("denied", note)}
            />
            <Button
              label="Approve"
              variant="primary"
              icon={<Icon icon={AllowedIcon} size="xsm" />}
              isLoading={props.isSaving}
              onClick={() => props.onDecide("approved", note)}
            />
          </>
        ) : undefined
      }
    >
      <PanelTabs value={tab} onChange={setTab}>
        <Tab value="details" label="Details" />
        <Tab value="history" label="Audit log" />
      </PanelTabs>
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
          ) : null}
        </>
      )}
    </PanelLayout>
  );
}
