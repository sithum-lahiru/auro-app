import type { DemoPolicy } from "../../../shared/services/demo/policy-types";
import type { Draft, Records, Step } from "../utils/draft";
import { CheckStep } from "./CheckStep";
import { FileStep, MatchStep } from "./FileSteps";
import { NameStep } from "./NameStep";
import { ReviewStep } from "./ReviewStep";
import { RulesStep } from "./RulesStep";
import { SettingsStep } from "./SettingsStep";
import { StartStep } from "./StartStep";
import { WhoStep } from "./WhoStep";

/** What every step is given. */
export type StepProps = {
  draft: Draft;
  records: Records;
  onChange: (draft: Draft) => void;
};

export type StepBodyProps = StepProps & {
  step: Step;
  /** The policy as it was, when it's being changed. */
  before?: DemoPolicy;
  /** Whether going on was refused, so what's missing shows. */
  isTried: boolean;
  onEdit: (step: Step) => void;
};

export function StepBody({ step, before, isTried, onEdit, ...props }: StepBodyProps) {
  switch (step) {
    case "start":
      return <StartStep {...props} />;
    case "name":
      return <NameStep {...props} />;
    case "who":
      return <WhoStep {...props} />;
    case "rules":
      return <RulesStep {...props} isTried={isTried} />;
    case "settings":
      return <SettingsStep {...props} />;
    case "file":
      return <FileStep {...props} />;
    case "match":
      return <MatchStep {...props} />;
    case "check":
      return <CheckStep {...props} />;
    case "review":
      return <ReviewStep {...props} before={before} onEdit={onEdit} />;
  }
}
