import { Drawer } from "@astryxdesign/core/Drawer";
import { EmptyState } from "@astryxdesign/core/EmptyState";
import { useToast } from "@astryxdesign/core/Toast";
import { useState } from "react";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";
import { useTrailQuery } from "../../../shared/hooks/use-demo-query";
import { rulesVersionAt } from "../../../shared/services/demo/trail";
import { TrailPanel } from "../views/TrailPanel";

export type TrailPanelSectionProps = { recordId?: string; onClose: () => void };

/** The open record, in the side panel. */
export function TrailPanelSection({ recordId, onClose }: TrailPanelSectionProps) {
  const { data } = useTrailQuery();
  const toast = useToast();
  // The last record stays while the panel slides out, so it doesn't empty first.
  const [shown, setShown] = useState(recordId);
  if (recordId && recordId !== shown) setShown(recordId);
  const record = data?.trail.find((one) => one.id === shown);
  const copyId = async (id: string) => {
    try {
      await navigator.clipboard.writeText(id);
      toast({ body: "Copied the record ID." });
    } catch {
      toast({ body: "The browser wouldn't copy it. Select the ID instead.", type: "error" });
    }
  };
  return (
    <Drawer
      isOpen={recordId !== undefined && data !== undefined}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      label="Record details"
      width={620}
    >
      {record && data ? (
        <TrailPanel
          record={record}
          access={data.access}
          policy={data.policies.find((policy) => policy.id === record.policyId)}
          rulesVersion={rulesVersionAt(data.policies, record.at)}
          onCopyId={() => void copyId(record.id)}
          onClose={onClose}
        />
      ) : shown ? (
        <PanelLayout title="Not found" onClose={onClose}>
          <EmptyState title="No record has this ID" />
        </PanelLayout>
      ) : null}
    </Drawer>
  );
}
