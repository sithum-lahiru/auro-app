import { Drawer } from "@astryxdesign/core/Drawer";
import { useState } from "react";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";
import { LoadProblem } from "../../../shared/components/layout/LoadProblem";
import { Spinner } from "../../../shared/components/ui";
import { problemOf, statusOf } from "../../../shared/services/api-error";
import { usePolicyQuery } from "../hooks/use-policy-query";
import { PolicyDetail, PolicyStatusChip } from "../views/PolicyDetail";

export type PolicyDetailSectionProps = {
  /** The open policy, or none. */
  policyKey?: string;
  onClose: () => void;
};

/** The open policy, in the side panel. */
export function PolicyDetailSection({ policyKey, onClose }: PolicyDetailSectionProps) {
  // The last policy stays while the panel slides out, so it doesn't empty first.
  const [shown, setShown] = useState(policyKey);
  if (policyKey && policyKey !== shown) setShown(policyKey);
  return (
    <Drawer
      isOpen={policyKey !== undefined}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      label="Policy details"
      width={620}
    >
      {shown ? <PanelBody key={shown} policyKey={shown} onClose={onClose} /> : null}
    </Drawer>
  );
}

/**
 * It fetches the detail itself, since the rules are only there and a shared link
 * may name a policy the list doesn't show (decision 4). A failure here leaves the
 * table showing.
 */
function PanelBody({ policyKey, onClose }: { policyKey: string; onClose: () => void }) {
  const query = usePolicyQuery(policyKey);
  return (
    <PanelLayout
      // The key until the detail loads, so a screen reader hears which policy it
      // is, and the not-found state names it.
      title={query.data?.name ?? policyKey}
      subtitle={query.data ? <PolicyStatusChip status={query.data.status} /> : undefined}
      onClose={onClose}
    >
      {query.isPending ? (
        <Spinner label="Loading the policy" />
      ) : query.isError && query.data === undefined ? (
        <LoadProblem
          title={problemOf(query.error)?.title}
          denied={statusOf(query.error) === 403}
          notFound={statusOf(query.error) === 404}
          onRetry={() => query.refetch()}
        />
      ) : (
        <PolicyDetail policy={query.data} />
      )}
    </PanelLayout>
  );
}
