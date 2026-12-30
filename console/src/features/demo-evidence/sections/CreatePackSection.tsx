import { Drawer } from "@astryxdesign/core/Drawer";
import { useState } from "react";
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
  // A new form each time it opens, kept while the panel slides out.
  const [form, setForm] = useState({ isOpen, key: isOpen ? 1 : 0 });
  if (form.isOpen !== isOpen) setForm({ isOpen, key: isOpen ? form.key + 1 : form.key });
  return (
    <Drawer
      isOpen={isOpen}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      label="Create evidence pack"
      width={480}
    >
      {form.key > 0 ? (
        <CreatePackForm
          key={form.key}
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
