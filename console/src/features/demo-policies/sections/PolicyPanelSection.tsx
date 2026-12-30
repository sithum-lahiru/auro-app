import { Button } from "@astryxdesign/core/Button";
import { Drawer } from "@astryxdesign/core/Drawer";
import { Text } from "@astryxdesign/core/Text";
import { useToast } from "@astryxdesign/core/Toast";
import { useState } from "react";
import { LoadState } from "../../../shared/components/astryx/LoadState";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";
import { useDemoMutation, useIsAdmin, useTrailQuery } from "../../../shared/hooks/use-demo-query";
import { library } from "../../../shared/services/demo/policy-library";
import { checksOf, coveredAgents, effectOf } from "../../../shared/services/demo/policy-rules";
import type { DemoPolicy, PolicyMode } from "../../../shared/services/demo/policy-types";
import { refusalOf } from "../../../shared/utils/refusal";
import { saveText } from "../../../shared/utils/save-file";
import { modeMeanings } from "../constants/choices";
import { policyFile } from "../utils/policy-file";
import type { Build, PolicyView } from "../utils/search-params";
import { ExportPanel } from "../views/ExportPanel";
import { ModeChip } from "../views/ModeChip";
import { ModeMenu } from "../views/ModeMenu";
import { ModePanel } from "../views/ModePanel";
import { PolicyPanel } from "../views/PolicyPanel";

export type PolicyPanelSectionProps = {
  policyId?: string;
  view: PolicyView;
  onViewChange: (view: PolicyView) => void;
  onClose: () => void;
  onBuild: (build: Exclude<Build, "new">) => void;
};

/** One policy, in the side panel. */
export function PolicyPanelSection(props: PolicyPanelSectionProps) {
  const { policyId, onClose } = props;
  // The last one stays while the panel slides out, so it doesn't empty first.
  const [shown, setShown] = useState(policyId);
  if (policyId && policyId !== shown) setShown(policyId);
  return (
    <Drawer
      isOpen={policyId !== undefined}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      label="Policy details"
      width={620}
    >
      {shown ? <PanelBody key={shown} {...props} policyId={shown} /> : null}
    </Drawer>
  );
}

const applyingMs = 5 * 60_000;

/** What the panel shows in place of the policy: a change of status, or its file. */
type Aside = { kind: "mode"; mode: PolicyMode } | { kind: "export" };

function PanelBody(props: PolicyPanelSectionProps & { policyId: string }) {
  const { policyId, view, onViewChange, onClose, onBuild } = props;
  const { data, isError, refetch } = useTrailQuery();
  const isAdmin = useIsAdmin();
  const toast = useToast();
  const [aside, setAside] = useState<Aside>();
  const setMode = useDemoMutation(
    (service, { mode, why }: { mode: PolicyMode; why: string }, who) =>
      service.setMode(policyId, mode, who, why),
  );
  const logExport = useDemoMutation((service, { id, name }: DemoPolicy, who) =>
    service.log({ who, did: "Exported a policy", on: name, link: { to: "policy", id } }),
  );
  const policy = data?.policies.find((one) => one.id === policyId);

  if (!data || !policy) {
    return (
      <PanelLayout title="Policy" onClose={onClose}>
        {data ? (
          <Text as="p">No policy has this address.</Text>
        ) : (
          <LoadState what="policy" isError={isError} onRetry={refetch} />
        )}
      </PanelLayout>
    );
  }
  const { items } = data.access;
  const last = policy.history[0]?.at;
  const isNew = last !== undefined && Date.now() - Date.parse(last) < applyingMs;
  const source = library.find((one) => one.id === policy.libraryId);

  if (aside?.kind === "mode") {
    const { mode } = aside;
    return (
      <ModePanel
        policy={policy}
        mode={mode}
        problems={
          mode === "off" ? [] : checksOf(policy, items).flatMap(({ problem }) => problem ?? [])
        }
        effects={effectOf(policy, mode === "on", { policies: data.policies, items })}
        isSaving={setMode.isPending}
        error={refusalOf(setMode.error)}
        onBack={() => setAside(undefined)}
        onClose={onClose}
        onSave={(why) =>
          setMode.mutate(
            { mode, why },
            {
              onSuccess: () => {
                setAside(undefined);
                toast({ body: "Saved. It takes effect within 5 minutes." });
              },
            },
          )
        }
      />
    );
  }
  if (aside?.kind === "export") {
    const text = policyFile(policy);
    return (
      <ExportPanel
        name={policy.name}
        text={text}
        onBack={() => setAside(undefined)}
        onClose={onClose}
        onDownload={() => {
          const file = `${policy.name.toLowerCase().replace(/[^a-z0-9]+/g, "-")}.txt`;
          saveText(file, text, "text/plain");
          logExport.mutate(policy);
          toast({ body: `Downloaded ${file}.` });
        }}
      />
    );
  }
  return (
    <PanelLayout
      title={policy.name}
      badge={<ModeChip mode={policy.mode} />}
      onClose={onClose}
      about={{
        text: modeMeanings[policy.mode],
        action: isAdmin ? (
          <ModeMenu mode={policy.mode} onChange={(mode) => setAside({ kind: "mode", mode })} />
        ) : undefined,
      }}
      notices={[
        isNew
          ? { status: "info", title: "The last change takes effect within 5 minutes." }
          : undefined,
      ]}
      footer={
        <>
          <Button label="Export" onClick={() => setAside({ kind: "export" })} />
          {isAdmin ? <Button label="Copy and edit" onClick={() => onBuild("copy")} /> : null}
          {/* A library policy's rules are Auro's, so only its settings can change. */}
          {isAdmin && (!source || source.needs.length > 0) ? (
            <Button
              label={source ? "Change settings" : "Change"}
              variant="primary"
              onClick={() => onBuild("change")}
            />
          ) : null}
        </>
      }
    >
      <PolicyPanel
        policy={policy}
        agentCount={coveredAgents(policy, items).length}
        hasSettings={source !== undefined && source.needs.length > 0}
        view={view}
        onViewChange={onViewChange}
      />
    </PanelLayout>
  );
}
