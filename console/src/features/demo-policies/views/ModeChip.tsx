import { Chip } from "../../../shared/components/ui";
import { policyModeTones } from "../../../shared/constants/trail-labels";
import { modeLabels } from "../../../shared/services/demo/demo-service";
import type { PolicyMode } from "../../../shared/services/demo/policy-types";

export function ModeChip({ mode }: { mode: PolicyMode }) {
  return <Chip tone={policyModeTones[mode]}>{modeLabels[mode]}</Chip>;
}
