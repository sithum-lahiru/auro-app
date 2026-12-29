import { useToast } from "@astryxdesign/core/Toast";
import { useState } from "react";
import { LoadState } from "../../../shared/components/astryx/LoadState";
import { useDemoMutation, useTrailQuery } from "../../../shared/hooks/use-demo-query";
import {
  changeDraft,
  changedPolicy,
  contentOf,
  copyDraft,
  type Draft,
  leaveStep,
  libraryDraft,
  newDraft,
  newPolicyOf,
  type Records,
  Start,
  saveProblem,
  stepsOf,
} from "../utils/draft";
import type { Build } from "../utils/search-params";
import { BuilderFrame } from "../views/BuilderFrame";
import { StepBody } from "../views/StepBody";

export type BuilderSectionProps = {
  build: Build;
  policyId?: string;
  libraryId?: string;
  onCancel: () => void;
  onSaved: (id: string) => void;
};

/** Writes a policy, one step at a time. Nothing is saved until the last one. */
export function BuilderSection(props: BuilderSectionProps) {
  const { data, isError, refetch } = useTrailQuery();
  if (!data) return <LoadState what="policies" isError={isError} onRetry={refetch} />;
  return <Builder {...props} records={{ policies: data.policies, items: data.access.items }} />;
}

/** The draft to start with, and the step it opens on. */
function firstDraft(
  { build, policyId, libraryId }: BuilderSectionProps,
  policies: Records["policies"],
) {
  const policy = policies.find((one) => one.id === policyId);
  if (policy && build === "change") return { draft: changeDraft(policy), step: 0 };
  if (policy && build === "copy") return { draft: copyDraft(policy, policies), step: 0 };
  const isAdded = policies.some((one) => one.libraryId === libraryId);
  const draft = libraryId && !isAdded ? libraryDraft(newDraft(), libraryId) : newDraft();
  // A library card was pressed, so how to start is already chosen.
  return draft.libraryId
    ? { draft: { ...draft, start: Start.library }, step: 1 }
    : { draft, step: 0 };
}

function Builder(props: BuilderSectionProps & { records: Records }) {
  const { records, onCancel, onSaved } = props;
  const [first] = useState(() => firstDraft(props, records.policies));
  const [draft, setDraft] = useState<Draft>(first.draft);
  const [at, setAt] = useState(first.step);
  const [problem, setProblem] = useState<string>();
  const toast = useToast();
  const save = useDemoMutation((service, saved: Draft, who) =>
    saved.changing
      ? service.changePolicy(saved.changing, contentOf(saved), who, saved.why.trim())
      : service.addPolicy(newPolicyOf(saved, records.items), who, saved.why.trim()),
  );
  const steps = stepsOf(draft);
  const step = steps[at] ?? "start";
  const before = changedPolicy(draft, records.policies);
  const goTo = (next: number) => {
    setProblem(undefined);
    setAt(next);
  };
  const goOn = () => {
    if (step === "review") {
      const found = saveProblem(draft, records);
      if (found) return setProblem(found);
      return save.mutate(draft, {
        onSuccess: (id) => {
          toast({ body: "Saved. It takes effect within 5 minutes." });
          onSaved(id);
        },
        onError: (error) => setProblem(error.message),
      });
    }
    const next = leaveStep(step, draft, records);
    if (typeof next === "string") return setProblem(next);
    setDraft(next);
    goTo(at + 1);
  };
  const title = before
    ? `Change ${before.name}`
    : draft.copyOf
      ? `Copy ${draft.copyOf}`
      : "New policy";
  return (
    <BuilderFrame
      title={title}
      steps={steps}
      at={at}
      problem={problem}
      saveLabel={before ? "Save changes" : "Save policy"}
      isSaving={save.isPending}
      onBack={at > 0 ? () => goTo(at - 1) : undefined}
      onNext={goOn}
      onCancel={onCancel}
    >
      <StepBody
        step={step}
        draft={draft}
        before={before}
        records={records}
        isTried={problem !== undefined}
        onChange={(next) => {
          setProblem(undefined);
          setDraft(next);
        }}
        onEdit={(name) => goTo(steps.indexOf(name))}
      />
    </BuilderFrame>
  );
}
