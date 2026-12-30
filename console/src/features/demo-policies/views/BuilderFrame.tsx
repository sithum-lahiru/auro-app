import { Banner } from "@astryxdesign/core/Banner";
import { Button } from "@astryxdesign/core/Button";
import { Step as StepMark, Stepper } from "@astryxdesign/core/Stepper";
import { type ReactNode, useEffect, useRef } from "react";
import { PageHeader } from "../../../shared/components/layout/PageHeader";
import type { Step } from "../utils/draft";

const labels: Record<Step, string> = {
  start: "Start",
  name: "Name",
  who: "Applies to",
  rules: "Rules",
  settings: "Your settings",
  file: "Policy file",
  match: "Match names",
  check: "Check",
  review: "Review",
};

export type BuilderFrameProps = {
  title: string;
  steps: Step[];
  at: number;
  /** Why it can't go on. */
  problem?: string;
  saveLabel: string;
  isSaving: boolean;
  /** Without it, this is the first step. */
  onBack?: () => void;
  onNext: () => void;
  onCancel: () => void;
  children: ReactNode;
};

/** The builder's steps along the top, the open one, and the way on. */
export function BuilderFrame(props: BuilderFrameProps) {
  const { title, steps, at, problem, saveLabel, isSaving, onBack, onNext, onCancel } = props;
  const body = useRef<HTMLElement>(null);
  const opened = useRef(at);
  const isLast = at === steps.length - 1;
  // The step is replaced, so focus moves to the new one, for a keyboard or screen reader.
  useEffect(() => {
    if (opened.current === at) return;
    opened.current = at;
    body.current?.focus();
  }, [at]);
  const name = steps[at] ? labels[steps[at]] : "";
  return (
    <div className="flex flex-col gap-6">
      <PageHeader title={title} />
      <div className="flex flex-col rounded-panel border border-line bg-surface">
        <div className="border-b border-line px-6 py-4">
          <Stepper activeStep={at} label="Steps" density="compact">
            {steps.map((step, index) => (
              <StepMark key={step} step={index} label={labels[step]} />
            ))}
          </Stepper>
        </div>
        <section
          ref={body}
          tabIndex={-1}
          aria-label={`Step ${at + 1} of ${steps.length}: ${name}`}
          className="flex min-h-90 flex-col gap-5 px-6 py-6 outline-none *:max-w-208"
        >
          {props.children}
        </section>
        {problem ? (
          <div role="alert">
            <Banner container="section" status="error" title={problem} />
          </div>
        ) : null}
        <div className="flex flex-wrap items-center gap-2 border-t border-line px-6 py-4">
          <Button label="Cancel" variant="ghost" className="mr-auto" onClick={onCancel} />
          <Button label="Back" isDisabled={!onBack} onClick={onBack} />
          <Button
            label={isLast ? saveLabel : "Next"}
            variant="primary"
            isLoading={isSaving}
            onClick={onNext}
          />
        </div>
      </div>
    </div>
  );
}
