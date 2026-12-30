import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { Text } from "@astryxdesign/core/Text";
import { TextArea } from "@astryxdesign/core/TextArea";
import { useState } from "react";
import { CrossIcon, RefusedIcon } from "../../../shared/components/astryx/icons";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";
import type { AccessItem } from "../../../shared/services/access/access-types";
import { agentsUsing } from "../../../shared/utils/grants";
import { countOf } from "../../../shared/utils/plural";
import type { Refusal } from "../../../shared/utils/refusal";
import { vendorNotice } from "../utils/vendor-notice";

type FlowProps = {
  isSaving: boolean;
  error?: Refusal;
  onClose: () => void;
  onCancel: () => void;
  onConfirm: (note: string) => void;
};

/** Blocks what was approved, or rejects what's new. Either needs a reason. */
export function StopFlow(props: FlowProps & { items: AccessItem[]; allItems: AccessItem[] }) {
  const { items } = props;
  const [reason, setReason] = useState("");
  const [first] = items;
  if (!first) return null;
  const isOne = items.length === 1;
  const verb = first.status === "new" ? "Reject" : "Block";
  const them = isOne ? "it" : "them";
  const effect = first.connection
    ? {
        title: "Every agent loses its tools until someone unblocks it.",
        description: `${countOf(agentsUsing(first.id, props.allItems).length, "agent")} in use`,
      }
    : {
        title: `Nobody can use ${them} through Auro until someone unblocks ${them}.`,
        description: vendorNotice(items)?.title,
      };
  return (
    <PanelLayout
      title={`${verb} ${isOne ? first.name : `${items.length} agents`}`}
      onClose={props.onClose}
      notices={[{ status: "warning", ...effect }]}
      error={props.error}
      footer={
        <>
          <Button label="Cancel" onClick={props.onCancel} />
          <Button
            label={verb}
            variant="destructive"
            icon={<Icon icon={verb === "Reject" ? CrossIcon : RefusedIcon} size="xsm" />}
            isDisabled={!reason.trim()}
            isLoading={props.isSaving}
            onClick={() => props.onConfirm(reason)}
          />
        </>
      }
    >
      <TextArea label="Reason" isRequired value={reason} onChange={setReason} maxLength={500} />
    </PanelLayout>
  );
}

/** Gives a blocked item back the access it had. */
export function UnblockFlow(props: FlowProps & { item: AccessItem }) {
  const [note, setNote] = useState("");
  return (
    <PanelLayout
      title={`Unblock ${props.item.name}`}
      onClose={props.onClose}
      error={props.error}
      footer={
        <>
          <Button label="Cancel" onClick={props.onCancel} />
          <Button
            label="Unblock"
            variant="primary"
            isLoading={props.isSaving}
            onClick={() => props.onConfirm(note)}
          />
        </>
      }
    >
      <Text as="p">It gets back the access it had before.</Text>
      <TextArea label="Note" isOptional value={note} onChange={setNote} maxLength={500} />
    </PanelLayout>
  );
}
