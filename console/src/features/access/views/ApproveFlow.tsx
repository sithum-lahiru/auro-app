import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { MetadataList, MetadataListItem } from "@astryxdesign/core/MetadataList";
import { Selector } from "@astryxdesign/core/Selector";
import { Step, Stepper } from "@astryxdesign/core/Stepper";
import { Text } from "@astryxdesign/core/Text";
import { TextArea } from "@astryxdesign/core/TextArea";
import { useState } from "react";
import { AllowedIcon } from "../../../shared/components/astryx/icons";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";
import type { AccessItem } from "../../../shared/services/access/access-types";
import { describeGrants } from "../../../shared/utils/grants";
import type { Refusal } from "../../../shared/utils/refusal";
import { vendorNotice } from "../utils/vendor-notice";
import { ToolSwitches } from "./ToolSwitches";

export type ApproveFlowProps = {
  items: AccessItem[];
  allItems: AccessItem[];
  people: string[];
  models: string[];
  isSaving: boolean;
  error?: Refusal;
  onClose: () => void;
  onApprove: (approval: { owners: Record<string, string>; grants: string[]; note: string }) => void;
};

/**
 * Approves one agent in three steps: its owner, its tools, and a check. Several
 * at once skip the tools, and start with none.
 */
export function ApproveFlow(props: ApproveFlowProps) {
  const { items } = props;
  const only = items.length === 1 ? items[0] : undefined;
  const [step, setStep] = useState(0);
  const [grants, setGrants] = useState<string[]>([]);
  const [note, setNote] = useState("");
  // Whoever made it is the likely owner, when they're someone Auro knows.
  const [owners, setOwners] = useState<Record<string, string>>(() =>
    Object.fromEntries(
      items
        .filter((item) => props.people.includes(item.createdBy))
        .map((item) => [item.id, item.createdBy]),
    ),
  );
  const steps = only ? ["Owner", "Tools", "Check"] : ["Owners", "Check"];
  const isLast = step === steps.length - 1;
  const hasOwners = items.every((item) => owners[item.id]);

  return (
    <PanelLayout
      title={only ? `Approve ${only.name}` : `Approve ${items.length} agents`}
      onClose={props.onClose}
      onBack={step > 0 ? () => setStep(step - 1) : undefined}
      isBackDisabled={props.isSaving}
      notices={[vendorNotice(items)]}
      error={props.error}
      footer={
        isLast ? (
          <Button
            label="Approve"
            variant="primary"
            icon={<Icon icon={AllowedIcon} size="xsm" />}
            isLoading={props.isSaving}
            onClick={() => props.onApprove({ owners, grants, note })}
          />
        ) : (
          <Button
            label="Next"
            variant="primary"
            isDisabled={!hasOwners}
            onClick={() => setStep(step + 1)}
          />
        )
      }
    >
      <Stepper activeStep={step} label="Approval steps">
        {steps.map((label, index) => (
          <Step key={label} step={index} label={label} />
        ))}
      </Stepper>
      {step === 0 ? (
        <>
          <Text as="p" color="secondary">
            The owner answers for it.
          </Text>
          {items.map((item) => (
            <Selector
              key={item.id}
              label={only ? "Owner" : item.name}
              placeholder="Choose a person"
              description={
                owners[item.id] && owners[item.id] === item.createdBy
                  ? "Created it. Change this if someone else answers for it."
                  : undefined
              }
              options={props.people}
              value={owners[item.id]}
              onChange={(owner) => {
                if (owner) setOwners({ ...owners, [item.id]: owner });
              }}
            />
          ))}
        </>
      ) : isLast ? (
        <>
          <MetadataList>
            {items.map((item) => (
              <MetadataListItem key={item.id} label={item.name}>
                Owner: {owners[item.id]}
              </MetadataListItem>
            ))}
            <MetadataListItem label="What it may use">
              {only
                ? describeGrants(grants, props.allItems)
                : "Nothing yet. Open each one later to choose."}
            </MetadataListItem>
          </MetadataList>
          <TextArea label="Note" isOptional value={note} onChange={setNote} maxLength={500} />
        </>
      ) : (
        <>
          <Text as="p" color="secondary">
            Everything starts off. You can change it later.
          </Text>
          <ToolSwitches
            models={props.models}
            servers={props.allItems.filter((item) => item.connection)}
            grants={grants}
            onChange={setGrants}
          />
        </>
      )}
    </PanelLayout>
  );
}
