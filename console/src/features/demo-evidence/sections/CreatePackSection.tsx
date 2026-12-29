import { Drawer } from "@astryxdesign/core/Drawer";
import { useDemoMutation } from "../../../shared/hooks/use-demo-query";
import type { AccessItem } from "../../../shared/services/access/access-types";
import type { DemoPolicy } from "../../../shared/services/demo/policy-types";
import type { DemoPack } from "../../../shared/services/demo/trail-types";
import { daysToChoose, lastMonth } from "../utils/pack-dates";
import { CreatePackForm } from "../views/CreatePackForm";

export type CreatePackSectionProps = {
  isOpen: boolean;
  onClose: () => void;
  /** The pack is being made. Closes the form too. */
  onCreated: () => void;
  policies: DemoPolicy[];
  /** The inventory, which the pack keeps as it is now. */
  items: AccessItem[];
  oldestRecord: string;
};

/** The form for a new pack, in the side panel. */
export function CreatePackSection(props: CreatePackSectionProps) {
  const { isOpen, onClose, onCreated, policies, items, oldestRecord } = props;
  const create = useDemoMutation((service, pack: Pick<DemoPack, "from" | "to" | "policy">, who) =>
    service.addPack({ ...pack, items }, who),
  );
  return (
    <Drawer
      isOpen={isOpen}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      label="Create evidence pack"
      width={480}
    >
      {isOpen ? (
        <CreatePackForm
          policies={policies}
          limits={daysToChoose(oldestRecord)}
          initial={lastMonth()}
          isSaving={create.isPending}
          onClose={onClose}
          onCreate={({ policyId, from, to }) => {
            const policy = policies.find((one) => one.id === policyId);
            create.mutate(
              { from, to, ...(policy ? { policy: { id: policy.id, name: policy.name } } : {}) },
              { onSuccess: onCreated },
            );
          }}
        />
      ) : null}
    </Drawer>
  );
}
