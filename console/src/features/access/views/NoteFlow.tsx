import { Button } from "@astryxdesign/core/Button";
import { Text } from "@astryxdesign/core/Text";
import { TextArea } from "@astryxdesign/core/TextArea";
import { useState } from "react";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";
import type { AccessItem } from "../../../shared/services/access/access-types";
import { agentsUsing } from "../../../shared/utils/grants";
import { VendorNote } from "./VendorNote";

type FlowProps = {
  isSaving: boolean;
  error?: string;
  onClose: () => void;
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
  return (
    <PanelLayout
      title={`${verb} ${isOne ? first.name : `${items.length} agents`}`}
      onClose={props.onClose}
      error={props.error}
      footer={
        <Button
          label={verb}
          variant="destructive"
          isDisabled={!reason.trim()}
          isLoading={props.isSaving}
          onClick={() => props.onConfirm(reason)}
        />
      }
    >
      <Text as="p">
        {first.connection
          ? `Every agent loses its tools until someone unblocks it. Agents using it now: ${agentsUsing(first.id, props.allItems).length}.`
          : `Nobody can use ${isOne ? "it" : "them"} through Auro until someone unblocks ${isOne ? "it" : "them"}.`}
      </Text>
      <VendorNote items={items} />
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
        <Button
          label="Unblock"
          variant="primary"
          isLoading={props.isSaving}
          onClick={() => props.onConfirm(note)}
        />
      }
    >
      <Text as="p">It gets back the access it had before.</Text>
      <TextArea label="Note" isOptional value={note} onChange={setNote} maxLength={500} />
    </PanelLayout>
  );
}
