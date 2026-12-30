import { Button } from "@astryxdesign/core/Button";
import { Heading } from "@astryxdesign/core/Heading";
import { Text } from "@astryxdesign/core/Text";
import { TextArea } from "@astryxdesign/core/TextArea";
import { useState } from "react";
import { PanelLayout } from "../../../shared/components/astryx/PanelLayout";
import type { Effect } from "../../../shared/services/demo/policy-rules";
import type { DemoPolicy, PolicyMode } from "../../../shared/services/demo/policy-types";
import type { Refusal } from "../../../shared/utils/refusal";
import { modeMeanings, whenItApplies } from "../constants/choices";
import { EffectList } from "./EffectList";

export type ModePanelProps = {
  policy: DemoPolicy;
  /** The status to change to. */
  mode: PolicyMode;
  /** The checks it fails, which stop it being switched on. */
  problems: string[];
  effects: Effect[];
  isSaving: boolean;
  error?: Refusal;
  onBack: () => void;
  onClose: () => void;
  onSave: (why: string) => void;
};

const verbs = { on: "Switch on", record: "Change to Record only", off: "Switch off" };

/** Asks before a policy's status changes, and shows what would change with it. */
export function ModePanel(props: ModePanelProps) {
  const { policy, mode, problems, effects, isSaving, error, onBack, onClose, onSave } = props;
  const [why, setWhy] = useState("");
  const [isTried, setIsTried] = useState(false);
  const title =
    mode === "record" ? `${verbs.record}: ${policy.name}` : `${verbs[mode]} ${policy.name}?`;
  if (problems.length > 0) {
    return (
      <PanelLayout
        title={title}
        onBack={onBack}
        onClose={onClose}
        notices={[
          {
            status: "error",
            title: "Auro can't switch this on yet.",
            description: problems.join(" "),
            role: "alert",
          },
        ]}
      >
        <Text as="p">{policy.purpose}</Text>
      </PanelLayout>
    );
  }
  return (
    <PanelLayout
      title={title}
      onClose={onClose}
      notices={[whenItApplies]}
      error={error}
      footer={
        <>
          <Button label="Cancel" onClick={onBack} />
          <Button
            label={verbs[mode]}
            variant="primary"
            isLoading={isSaving}
            onClick={() => (why.trim() ? onSave(why.trim()) : setIsTried(true))}
          />
        </>
      }
    >
      <Text as="p">{modeMeanings[mode]}</Text>
      {/* One that wasn't on stops nothing now either, so there's nothing to compare. */}
      {mode === "on" || policy.mode === "on" ? (
        <section className="flex flex-col gap-3">
          <Heading level={3}>What changes</Heading>
          <EffectList effects={effects} rules={policy.rules} />
          {policy.mode === "on" ? (
            <Text as="p" color="secondary">
              In the last 7 days: {policy.activity}.
            </Text>
          ) : null}
        </section>
      ) : null}
      <TextArea
        label="Why?"
        description="Kept in the audit log."
        rows={3}
        htmlMaxLength={500}
        value={why}
        onChange={setWhy}
        status={
          isTried && !why.trim()
            ? { type: "error", message: "Say why. It is kept in the audit log." }
            : undefined
        }
      />
    </PanelLayout>
  );
}
